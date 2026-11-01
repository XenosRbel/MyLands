package game

import (
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/rules"
)

// Wear of village buildings (ML-M02 slice 15b, GAME_RULES R-CITY-11, PROPOSED P-067, P-068, P-070, P-076).
// A shut gate wears every village building down in a straight line. There is no timer per building:
//   - village_buildings.durability is the value at decay_since, and decay_since is NULL while nothing wears;
//   - the gate event "closing → closed" sets decay_since and plans one village_ruin event per building;
//   - the gate event "opening → open" folds the wear into durability and clears decay_since.
// The real value is rules.Durability(durability, decay_since, now). The wear also runs while the gate opens.

type wornRow struct {
	id, village, cell int64
	building          string
	durability        int
	since             *time.Time
}

func (c *pctx) villageRows(cityID int64, wearing bool) ([]wornRow, error) {
	q := `SELECT id, village, cell, building_id, durability, decay_since FROM village_buildings WHERE city_id=$1 AND decay_since IS NULL ORDER BY id`
	if wearing {
		q = `SELECT id, village, cell, building_id, durability, decay_since FROM village_buildings WHERE city_id=$1 AND decay_since IS NOT NULL ORDER BY id`
	}
	rows, err := c.tx.Query(c.ctx, q, cityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []wornRow
	for rows.Next() {
		var r wornRow
		if err := rows.Scan(&r.id, &r.village, &r.cell, &r.building, &r.durability, &r.since); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (c *pctx) planRuin(id int64, durability int, since time.Time) error {
	return schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "village_ruin", id,
		rules.RuinAt(durability, since, c.worldSpeed(), c.p.Params.Villages.DecaySeconds))
}

// startVillageDecay runs when the gate becomes closed.
func (c *pctx) startVillageDecay(ci *City) error {
	if c.p.Params.Villages == nil {
		return nil
	}
	list, err := c.villageRows(ci.ID, false)
	if err != nil {
		return err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE village_buildings SET decay_since=$2 WHERE city_id=$1 AND decay_since IS NULL`, ci.ID, c.now); err != nil {
		return err
	}
	for _, r := range list {
		if err := c.planRuin(r.id, r.durability, c.now); err != nil {
			return err
		}
	}
	return nil
}

// foldVillageDecay runs when the gate becomes open: the wear stops and is saved. A building at zero vanishes.
func (c *pctx) foldVillageDecay(ci *City) error {
	vp := c.p.Params.Villages
	if vp == nil {
		return nil
	}
	list, err := c.villageRows(ci.ID, true)
	if err != nil {
		return err
	}
	for _, r := range list {
		if err := c.cancelRuinEvents(r.id); err != nil {
			return err
		}
		d := rules.Durability(r.durability, *r.since, c.now, c.worldSpeed(), vp.DecaySeconds)
		if d <= 0 {
			if err := c.removeWorn(ci, r); err != nil {
				return err
			}
			continue
		}
		if _, err := c.tx.Exec(c.ctx, `UPDATE village_buildings SET durability=$2, decay_since=NULL WHERE id=$1`, r.id, d); err != nil {
			return err
		}
	}
	return c.refreshVillages(ci)
}

func (c *pctx) cancelRuinEvents(id int64) error {
	_, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='village_ruin' AND ref_id=$1 AND status='pending'`, id)
	return err
}

// removeWorn deletes a building that wore out (P-070). The cell and its deposit stay.
func (c *pctx) removeWorn(ci *City, r wornRow) error {
	if _, err := c.tx.Exec(c.ctx, `DELETE FROM village_buildings WHERE id=$1`, r.id); err != nil {
		return err
	}
	return notify(c.ctx, c.tx, c.pl.ID, "village_ruin", map[string]any{"cityId": ci.ID, "village": r.village, "cell": r.cell, "item": r.building})
}

// villageRuin is the event handler. It is idempotent: a missing row, a deleted city or a building that does not
// wear any more changes nothing. An early event plans itself again for the real end (rounding, a changed speed).
func (c *pctx) villageRuin(id int64) error {
	vp := c.p.Params.Villages
	var cityID int64
	var r wornRow
	err := c.tx.QueryRow(c.ctx, `SELECT city_id, id, village, cell, building_id, durability, decay_since FROM village_buildings WHERE id=$1 FOR UPDATE`, id).
		Scan(&cityID, &r.id, &r.village, &r.cell, &r.building, &r.durability, &r.since)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	ci := c.city(cityID)
	if vp == nil || ci == nil || r.since == nil {
		return nil
	}
	if rules.Durability(r.durability, *r.since, c.now, c.worldSpeed(), vp.DecaySeconds) > 0 {
		return c.planRuin(r.id, r.durability, *r.since)
	}
	if err := c.removeWorn(ci, r); err != nil {
		return err
	}
	return c.refreshVillages(ci)
}
