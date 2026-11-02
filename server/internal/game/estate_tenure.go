package game

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// estateRow is a live outer estate (status active, not yet expired at the transaction time).
type estateRow struct {
	ID        int64
	X, Y      int
	Kind      string
	Level     int
	ExpiresAt time.Time
}

// usesEstates tells whether the pack has outer estates. Then only estate tiles can be held (PROPOSED P-043).
func (c *pctx) usesEstates() bool { return c.p.Params.Estates != nil && len(c.p.Estates) > 0 }

// estateAt returns the live estate at a tile, or nil. An unowned estate whose time has passed counts as gone.
func (c *pctx) estateAt(x, y int, forUpdate bool) (*estateRow, error) {
	q := `SELECT id, x, y, kind, level, expires_at FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active' AND expires_at > $4`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	e := &estateRow{}
	err := c.tx.QueryRow(c.ctx, q, c.pl.WorldID, x, y, c.now).Scan(&e.ID, &e.X, &e.Y, &e.Kind, &e.Level, &e.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return e, err
}

// isEstateTile tells whether a live (not yet ended) estate stands on the tile, even one past its time.
func (c *pctx) isEstateTile(x, y int) (bool, error) {
	var ok bool
	err := c.tx.QueryRow(c.ctx, `SELECT EXISTS(SELECT 1 FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active')`, c.pl.WorldID, x, y).Scan(&ok)
	return ok, err
}

// openTenure starts an ownership period and schedules the owner expiry event. The period id is the event ref.
func (c *pctx) openTenure(est *estateRow, playerID int64) error {
	var id int64
	if err := c.tx.QueryRow(c.ctx, `INSERT INTO estate_tenures(estate_id, player_id, started_at) VALUES ($1,$2,$3) RETURNING id`, est.ID, playerID, c.now).Scan(&id); err != nil {
		return err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE estates SET stock='{}', stock_updated_at=$2 WHERE id=$1`, est.ID, c.now); err != nil {
		return err
	}
	return schedule(c.ctx, c.tx, c.pl.WorldID, playerID, "estate_expire", id, est.ExpiresAt)
}

// closeTenureAt ends the open ownership period of the estate at a tile, if there is one, and returns the id and the
// player of the closed period (0 when none was open). The pending expiry event stays: it becomes a no-op because its
// period is closed.
func (c *pctx) closeTenureAt(x, y int, reason string) (tenure, player int64, err error) {
	err = c.tx.QueryRow(c.ctx, `UPDATE estate_tenures SET ended_at=$4, end_reason=$5
		WHERE ended_at IS NULL AND estate_id IN (SELECT id FROM estates WHERE world_id=$1 AND x=$2 AND y=$3) RETURNING id, player_id`, c.pl.WorldID, x, y, c.now, reason).Scan(&tenure, &player)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil
	}
	return tenure, player, err
}

// estateExpire ends an owned estate at its expiry time (event handler, idempotent).
// Lock order: tile, estate, tenure, stationed missions.
func (c *pctx) estateExpire(tenureID int64) error {
	var estateID, owner int64
	var ended *time.Time
	var x, y int
	err := c.tx.QueryRow(c.ctx, `SELECT t.estate_id, t.player_id, t.ended_at, e.x, e.y FROM estate_tenures t JOIN estates e ON e.id=t.estate_id WHERE t.id=$1`, tenureID).
		Scan(&estateID, &owner, &ended, &x, &y)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if ended != nil || owner != c.pl.ID {
		return nil
	}
	if _, err := c.tile(x, y, true); err != nil {
		return err
	}
	var expires time.Time
	var status string
	if err := c.tx.QueryRow(c.ctx, `SELECT status, expires_at FROM estates WHERE id=$1 FOR UPDATE`, estateID).Scan(&status, &expires); err != nil {
		return err
	}
	var open bool
	if err := c.tx.QueryRow(c.ctx, `SELECT ended_at IS NULL FROM estate_tenures WHERE id=$1 FOR UPDATE`, tenureID).Scan(&open); err != nil {
		return err
	}
	if !open || status != "active" || expires.After(c.now) { // captured, abandoned or renewed meanwhile
		return nil
	}
	st, err := c.stationedAtTile(x, y, true)
	if err != nil {
		return err
	}
	for _, m := range st {
		if m.PlayerID == c.pl.ID {
			if err := c.escapeHome(m, x, y, "expired"); err != nil {
				return err
			}
		}
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE estate_tenures SET ended_at=$2, end_reason='expired' WHERE id=$1`, tenureID, c.now); err != nil {
		return err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE estates SET status='ended', ended_at=$2 WHERE id=$1`, estateID, c.now); err != nil {
		return err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE tiles SET owner_player_id=NULL, owner_since=NULL, yield_collected_at=NULL WHERE world_id=$1 AND x=$2 AND y=$3`, c.pl.WorldID, x, y); err != nil {
		return err
	}
	_ = notify(c.ctx, c.tx, c.pl.ID, "estate_expired", map[string]any{"x": x, "y": y})
	return nil
}

// escapeHome sends a stationed garrison home as an escape: no bonuses, the combat minimum, no recall (P-019, P-046).
func (c *pctx) escapeHome(m *Mission, x, y int, outcome string) error {
	hx, hy, err := c.homeCoords(m)
	if err != nil {
		return err
	}
	secs := rules.TravelSeconds(rules.Distance(x, y, hx, hy), c.speedOf(m.Units, rules.NewMods()), 0, c.worldSpeed(), c.p.Params.MinTravelSeconds)
	addResult(m, "outcome", outcome)
	return c.sendBack(m, time.Duration(secs)*time.Second)
}

// homeCoords is the position of the home city of a mission, read from the database because the mission
// may belong to another player than the one in this transaction. A deleted home falls back to the capital.
func (c *pctx) homeCoords(m *Mission) (int, int, error) {
	var x, y int
	err := c.tx.QueryRow(c.ctx, `SELECT x, y FROM cities WHERE id=$1 AND deleted_at IS NULL`, m.FromCityID).Scan(&x, &y)
	if errors.Is(err, pgx.ErrNoRows) {
		err = c.tx.QueryRow(c.ctx, `SELECT x, y FROM cities WHERE player_id=$1 AND deleted_at IS NULL ORDER BY is_capital DESC, id LIMIT 1`, m.PlayerID).Scan(&x, &y)
	}
	return x, y, err
}

func (c *pctx) estateDef(kind string) *pack.EstateDef {
	for i := range c.p.Estates {
		if c.p.Estates[i].ID == kind {
			return &c.p.Estates[i]
		}
	}
	return nil
}

// estateDefended tells whether a defensive building stands on the estate. Such an estate cannot be captured (P-044).
func (c *pctx) estateDefended(estateID int64) (bool, error) {
	par := c.p.Params.Estates
	if par == nil || len(par.DefensiveBuildings) == 0 {
		return false, nil
	}
	var n int
	err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM estate_buildings WHERE estate_id=$1 AND building_id = ANY($2) AND level >= 1`, estateID, par.DefensiveBuildings).Scan(&n)
	return n > 0, err
}

// captureEstate moves the estate to the attacker: the old tenure ends as captured, a new one opens, and every
// building loses captureDamageLevels levels. A start building of the estate type never drops below level 1 (P-045).
func (c *pctx) captureEstate(est *estateRow, attacker int64) error {
	old, oldPlayer, err := c.closeTenureAt(est.X, est.Y, "captured")
	if err != nil {
		return err
	}
	if old != 0 { // the old owner cancels the queued orders of the lost period when it settles (P-082)
		if err := schedule(c.ctx, c.tx, c.pl.WorldID, oldPlayer, "estate_lost", old, c.now); err != nil {
			return err
		}
	}
	if err := c.openTenure(est, attacker); err != nil {
		return err
	}
	dmg := 0
	if par := c.p.Params.Estates; par != nil {
		dmg = par.CaptureDamageLevels
	}
	if dmg <= 0 {
		return nil
	}
	var keep []string
	if d := c.estateDef(est.Kind); d != nil {
		for b := range d.StartBuildings {
			keep = append(keep, b)
		}
	}
	if _, err := c.tx.Exec(c.ctx, `DELETE FROM estate_buildings WHERE estate_id=$1 AND level - $2 < 1 AND building_id <> ALL($3)`, est.ID, dmg, keep); err != nil {
		return err
	}
	_, err = c.tx.Exec(c.ctx, `UPDATE estate_buildings SET level = GREATEST(level - $2, 1) WHERE estate_id=$1`, est.ID, dmg)
	return err
}

// estateLost is the event handler of the player who lost an estate period: it cancels the queued orders of that
// period with the standard refund. It is idempotent and ignores a period that is open or belongs to another player.
func (c *pctx) estateLost(tenureID int64) error {
	var player int64
	var ended *time.Time
	err := c.tx.QueryRow(c.ctx, `SELECT player_id, ended_at FROM estate_tenures WHERE id=$1`, tenureID).Scan(&player, &ended)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if player != c.pl.ID || ended == nil {
		return nil
	}
	return c.cancelEstateJobsOfTenure(tenureID)
}
