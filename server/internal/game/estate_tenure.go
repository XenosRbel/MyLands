package game

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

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

// openTenure starts an ownership period and schedules the owner expiry event. The period id is the event ref.
func (c *pctx) openTenure(est *estateRow, playerID int64) error {
	var id int64
	if err := c.tx.QueryRow(c.ctx, `INSERT INTO estate_tenures(estate_id, player_id, started_at) VALUES ($1,$2,$3) RETURNING id`, est.ID, playerID, c.now).Scan(&id); err != nil {
		return err
	}
	return schedule(c.ctx, c.tx, c.pl.WorldID, playerID, "estate_expire", id, est.ExpiresAt)
}

// closeTenureAt ends the open ownership period of the estate at a tile, if there is one.
// The pending expiry event stays: it becomes a no-op because its period is closed.
func (c *pctx) closeTenureAt(x, y int, reason string) error {
	_, err := c.tx.Exec(c.ctx, `UPDATE estate_tenures SET ended_at=$4, end_reason=$5
		WHERE ended_at IS NULL AND estate_id IN (SELECT id FROM estates WHERE world_id=$1 AND x=$2 AND y=$3)`, c.pl.WorldID, x, y, c.now, reason)
	return err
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
	home := c.city(m.FromCityID)
	if home == nil {
		home = c.capital()
	}
	secs := rules.TravelSeconds(rules.Distance(x, y, home.X, home.Y), c.speedOf(m.Units, rules.NewMods()), 0, c.worldSpeed(), c.p.Params.MinTravelSeconds)
	addResult(m, "outcome", outcome)
	return c.sendBack(m, time.Duration(secs)*time.Second)
}
