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
	Renewals   int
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
	q := `SELECT id, kind, level, resource_id, stock, stock_updated_at, expires_at, renewals FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active'`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	e := &estateStockRow{}
	err := c.tx.QueryRow(c.ctx, q, c.pl.WorldID, x, y).Scan(&e.ID, &e.Kind, &e.Level, &e.ResourceID, &e.Stock, &e.UpdatedAt, &e.ExpiresAt, &e.Renewals)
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
	premium := false
	if rs := c.p.Resource(res); rs != nil && rs.Kind == "premium" {
		premium = true // pearls go to the wallet of the account, not to a city (D-23)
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
	if premium {
		return got, c.creditPearls(whole, "estate_yield", fmt.Sprintf("estate:%d:%d", e.ID, c.now.UnixNano()))
	}
	_, err = c.grant(ci, got, "estate_yield", fmt.Sprintf("estate:%d", e.ID))
	return got, err
}

// creditPearls adds pearls to the wallet of the player account (PROPOSED D-23, risk R-02 accepted by the customer).
func (c *pctx) creditPearls(n int64, reason, ref string) error {
	walletID, err := c.walletID()
	if err != nil {
		return err
	}
	_, err = c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref) VALUES ($1,$2,$3,$4)`, walletID, n, reason, ref)
	return err
}

// RenewResult describes a paid estate renewal.
type RenewResult struct {
	Price     int64     `json:"price"`
	Renewals  int       `json:"renewals"`
	ExpiresAt time.Time `json:"expiresAt"`
	Balance   int64     `json:"balance"`
}

// RenewEstate adds renewal.days to the life of an owned estate for base × growth^renewals pearls
// (PROPOSED P-047). The count belongs to the estate and survives a capture. The owner expiry event moves.
func (c *pctx) RenewEstate(x, y int) (*RenewResult, error) {
	t, err := c.tile(x, y, true)
	if err != nil {
		return nil, err
	}
	if t.Owner == nil || *t.Owner != c.pl.ID {
		return nil, rule("not_owner", "you do not own this territory")
	}
	e, err := c.loadEstateStock(x, y, true)
	if err != nil {
		return nil, err
	}
	par := c.p.Params.Estates
	if e == nil || par == nil || !e.ExpiresAt.After(c.now) {
		return nil, rule("not_an_estate", "no live estate stands here")
	}
	if d := c.estateDef(e.Kind); d == nil || !d.Renewable {
		return nil, rule("not_renewable", "this estate cannot be renewed")
	}
	price := int64(math.Round(float64(par.Renewal.Base) * math.Pow(par.Renewal.Growth, float64(e.Renewals))))
	walletID, err := c.walletID()
	if err != nil {
		return nil, err
	}
	if err := c.requirePremium(walletID, price); err != nil {
		return nil, err
	}
	n := e.Renewals + 1
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref) VALUES ($1,$2,'service_spend',$3)`,
		walletID, -price, fmt.Sprintf("estate:%d:renew:%d", e.ID, n)); err != nil {
		return nil, err
	}
	expires := e.ExpiresAt.Add(time.Duration(par.Renewal.Days) * 24 * time.Hour)
	if _, err := c.tx.Exec(c.ctx, `UPDATE estates SET renewals=$2, expires_at=$3 WHERE id=$1`, e.ID, n, expires); err != nil {
		return nil, err
	}
	var tenure int64
	if err := c.tx.QueryRow(c.ctx, `SELECT id FROM estate_tenures WHERE estate_id=$1 AND ended_at IS NULL AND player_id=$2`, e.ID, c.pl.ID).Scan(&tenure); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='estate_expire' AND ref_id=$1 AND status='pending'`, tenure); err != nil {
		return nil, err
	}
	if err := schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "estate_expire", tenure, expires); err != nil {
		return nil, err
	}
	res := &RenewResult{Price: price, Renewals: n, ExpiresAt: expires}
	err = c.tx.QueryRow(c.ctx, `SELECT balance FROM premium_wallets WHERE id=$1`, walletID).Scan(&res.Balance)
	return res, err
}
