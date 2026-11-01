package game

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
)

// Estate stock (ML-M02, GAME_RULES R-EST-3, PROPOSED P-037, P-055). An owned estate produces perHour of its
// resource for its level. The stock accrues lazily from stock_updated_at and stops at territoryYieldCapHours.
// A new tenure starts with an empty stock, so a capture does not hand over the old stock.

type estateStockRow struct {
	ID         int64
	Kind       string
	Level      int
	ResourceID *string
	Stock      map[string]int64 // milli units
	UpdatedAt  time.Time
	ExpiresAt  time.Time
}

// estateProduction returns the produced resource and the whole units per hour of the estate level.
func (c *pctx) estateProduction(kind string, level int, resourceID *string) (string, int64) {
	d := c.estateDef(kind)
	if d == nil {
		return "", 0
	}
	res := d.Resource
	if res == "" && resourceID != nil {
		res = *resourceID
	}
	per := d.PerHour[res]
	if level < 1 || level > len(per) {
		return res, 0
	}
	return res, per[level-1]
}

// loadEstateStock reads the active estate on a tile, even one past its time while its owner still holds it.
func (c *pctx) loadEstateStock(x, y int, forUpdate bool) (*estateStockRow, error) {
	q := `SELECT id, kind, level, resource_id, stock, stock_updated_at, expires_at FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active'`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	e := &estateStockRow{}
	err := c.tx.QueryRow(c.ctx, q, c.pl.WorldID, x, y).Scan(&e.ID, &e.Kind, &e.Level, &e.ResourceID, &e.Stock, &e.UpdatedAt, &e.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return e, err
}

// accrued returns the resource, the stock in milli units at the transaction time and the time it was computed to.
func (c *pctx) accrued(e *estateStockRow) (string, int64, time.Time) {
	res, per := c.estateProduction(e.Kind, e.Level, e.ResourceID)
	end := c.now
	if e.ExpiresAt.Before(end) {
		end = e.ExpiresAt
	}
	if res == "" || per <= 0 || !end.After(e.UpdatedAt) {
		return res, e.Stock[res], e.UpdatedAt
	}
	hours := end.Sub(e.UpdatedAt).Hours() * c.worldSpeed()
	add := int64(math.Floor(float64(per) * 1000 * hours))
	limit := per * 1000 * int64(c.p.Params.TerritoryYieldCapHours)
	return res, min(e.Stock[res]+add, limit), end
}

// estatePending is the whole units a view shows for an owned estate; ok is false for a tile without an estate.
func (c *pctx) estatePending(x, y int) (pending pack.Amounts, resource string, ok bool, err error) {
	e, err := c.loadEstateStock(x, y, false)
	if err != nil || e == nil {
		return nil, "", false, err
	}
	res, milli, _ := c.accrued(e)
	out := pack.Amounts{}
	if n := milli / 1000; n > 0 {
		out[res] = n
	}
	return out, res, true, nil
}

// collectEstate moves the whole units of the stock to a city (ledger reason estate_yield).
func (c *pctx) collectEstate(ci *City, x, y int) (pack.Amounts, error) {
	e, err := c.loadEstateStock(x, y, true)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, rule("not_an_estate", "no estate stands here")
	}
	res, milli, end := c.accrued(e)
	if rs := c.p.Resource(res); rs != nil && rs.Kind == "premium" {
		return nil, rule("premium_yield_unavailable", "pearl yield is credited to the wallet by a later slice")
	}
	whole := milli / 1000
	rest := map[string]int64{}
	if r := milli % 1000; r > 0 {
		rest[res] = r
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE estates SET stock=$2, stock_updated_at=$3 WHERE id=$1`, e.ID, rest, end); err != nil {
		return nil, err
	}
	got := pack.Amounts{}
	if whole <= 0 {
		return got, nil
	}
	got[res] = whole
	_, err = c.grant(ci, got, "estate_yield", fmt.Sprintf("estate:%d", e.ID))
	return got, err
}
