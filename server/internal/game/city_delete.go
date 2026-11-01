package game

import (
	"slices"
	"strconv"
	"time"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// attackWarning is the real-time window before an arriving attack in which a city cannot be deleted
// (PROPOSED P-016, taken from the capital transfer rule). It is scaled by the world speed.
const attackWarningSeconds = 6 * 3600

// DeleteResult describes a deleted city.
type DeleteResult struct {
	CityID            int64  `json:"cityId"`
	DestinationCityID int64  `json:"destinationCityId"`
	EscapeMissionID   *int64 `json:"escapeMissionId,omitempty"`
}

// DeleteCity soft-deletes a non-capital city (ML-M01, GAME_RULES R-CITY-5, PROPOSED P-015..P-024).
// Buildings and stock are lost. Troops leave on an escape mission to the nearest remaining city.
// The caller holds the player and city locks (WithCity), so no other command runs on the city meanwhile.
func (c *pctx) DeleteCity(ci *City, confirm bool) (*DeleteResult, error) {
	if _, err := rules.PlanCityDeletion(ci.IsCapital, nil); err != nil {
		return nil, rule("capital_not_deletable", "the capital cannot be deleted")
	}
	if !confirm {
		return nil, rule("confirm_required", "deleting a city needs confirm=true")
	}
	var n int
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM missions WHERE player_id=$1 AND status <> 'done' AND (from_city_id=$2 OR target_city_id=$2)`,
		c.pl.ID, ci.ID).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, rule("city_has_missions", "finish or recall the missions of this city first")
	}
	horizon := c.now.Add(c.scaledSeconds(attackWarningSeconds))
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM missions WHERE target_city_id=$1 AND kind='attack' AND status='outbound' AND player_id <> $2 AND arrive_at <= $3`,
		ci.ID, c.pl.ID, horizon).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, rule("attack_incoming", "an attack arrives soon; the city cannot be deleted now")
	}
	var refs []rules.CityRef
	for _, o := range c.cities {
		if o != ci {
			refs = append(refs, rules.CityRef{ID: o.ID, X: o.X, Y: o.Y, Capital: o.IsCapital})
		}
	}
	nearest, ok := rules.NearestCity(ci.X, ci.Y, refs)
	if !ok {
		return nil, rule("no_destination", "the player has no other city")
	}
	dest := c.city(nearest.ID)
	res := &DeleteResult{CityID: ci.ID, DestinationCityID: dest.ID}

	if err := c.withdrawStationed(ci); err != nil {
		return nil, err
	}
	escape, _ := rules.PlanCityDeletion(false, ci.Units)
	if len(escape) > 0 {
		id, err := c.dispatchEscape(ci, dest, escape)
		if err != nil {
			return nil, err
		}
		res.EscapeMissionID = &id
		ci.Units = map[string]int64{}
	}
	// idle heroes go to the destination city (P-024)
	if _, err := c.tx.Exec(c.ctx, `UPDATE heroes SET home_city_id=$2 WHERE home_city_id=$1 AND player_id=$3`, ci.ID, dest.ID, c.pl.ID); err != nil {
		return nil, err
	}
	// build and train die with the city, research is player-wide and moves (P-022)
	if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='job' AND status='pending'
		AND ref_id IN (SELECT id FROM jobs WHERE city_id=$1 AND kind IN ('build','train') AND status='queued')`, ci.ID); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET status='cancelled' WHERE city_id=$1 AND kind IN ('build','train') AND status='queued'`, ci.ID); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `DELETE FROM village_buildings WHERE city_id=$1`, ci.ID); err != nil { // no CASCADE on a soft delete
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET city_id=$2 WHERE city_id=$1 AND kind='research' AND status='queued'`, ci.ID, dest.ID); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='gate' AND ref_id=$1 AND status='pending'`, ci.ID); err != nil {
		return nil, err
	}
	// open market orders: the escrow is lost with the city (P-017)
	if _, err := c.tx.Exec(c.ctx, `UPDATE market_orders SET status='cancelled', closed_at=$2 WHERE city_id=$1 AND status='open'`, ci.ID, c.now); err != nil {
		return nil, err
	}
	// premium stock never burns: it moves to the destination; the rest is written off in the ledger
	lost := rules.Whole(ci.Res)
	moved := pack.Amounts{}
	for r, v := range lost {
		if rs := c.p.Resource(r); rs != nil && rs.Kind == "premium" {
			moved[r] = v
			delete(lost, r)
		}
	}
	for r, v := range lost {
		if v <= 0 {
			delete(lost, r)
		}
	}
	if len(lost)+len(moved) > 0 {
		if err := c.spend(ci, mergeAmounts(lost, moved), "city_deleted", cityRef(ci.ID)); err != nil {
			return nil, err
		}
		if len(moved) > 0 {
			if _, err := c.grant(dest, moved, "city_deleted_transfer", cityRef(ci.ID)); err != nil {
				return nil, err
			}
		}
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE tiles SET city_id=NULL WHERE city_id=$1`, ci.ID); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE cities SET deleted_at=$2, units='{}', resources=$3 WHERE id=$1`, ci.ID, c.now, ci.Res); err != nil {
		return nil, err
	}
	c.cities = slices.DeleteFunc(c.cities, func(o *City) bool { return o == ci })
	return res, c.refreshAway(dest)
}

func cityRef(id int64) string { return "city:" + strconv.FormatInt(id, 10) }

func mergeAmounts(a, b pack.Amounts) pack.Amounts {
	out := pack.Amounts{}
	for r, v := range a {
		out[r] += v
	}
	for r, v := range b {
		out[r] += v
	}
	return out
}

// withdrawStationed sends foreign reinforcements stationed in the city back home.
func (c *pctx) withdrawStationed(ci *City) error {
	rows, err := c.tx.Query(c.ctx, `SELECT `+missionCols+` FROM missions WHERE target_city_id=$1 AND status='stationed' ORDER BY id FOR UPDATE`, ci.ID)
	if err != nil {
		return err
	}
	var ms []*Mission
	for rows.Next() {
		m, err := scanMission(rows)
		if err != nil {
			rows.Close()
			return err
		}
		ms = append(ms, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range ms {
		addResult(m, "outcome", "withdrawn")
		if err := c.sendBack(m, m.ArriveAt.Sub(m.DepartAt)); err != nil {
			return err
		}
	}
	return nil
}

// dispatchEscape sends the garrison of a deleted city to dest. The speed has no bonuses of race, hero,
// science or rune, the floor is the combat minimum, and the mission cannot be recalled (P-019).
// The mission belongs to dest: upkeep and the return both use the surviving city.
func (c *pctx) dispatchEscape(from, dest *City, units map[string]int64) (int64, error) {
	dist := rules.Distance(from.X, from.Y, dest.X, dest.Y)
	secs := rules.TravelSeconds(dist, c.speedOf(units, rules.NewMods()), 0, c.worldSpeed(), c.p.Params.MinTravelSeconds)
	m := &Mission{PlayerID: c.pl.ID, FromCityID: dest.ID, Kind: "reinforce", TargetX: dest.X, TargetY: dest.Y, TargetCityID: &dest.ID,
		Units: units, UpkeepUnits: units, Cargo: pack.Amounts{}, Status: "outbound", Options: map[string]any{"escape": true},
		DepartAt: c.now, ArriveAt: c.now.Add(time.Duration(secs) * time.Second), Result: map[string]any{}}
	if err := c.tx.QueryRow(c.ctx, `INSERT INTO missions(world_id, player_id, from_city_id, kind, target_x, target_y, target_city_id, units, upkeep_units, cargo, options, depart_at, arrive_at, status)
		VALUES ($1,$2,$3,'reinforce',$4,$5,$6,$7,$7,$8,$9,$10,$11,'outbound') RETURNING id`,
		c.pl.WorldID, c.pl.ID, dest.ID, dest.X, dest.Y, dest.ID, units, m.Cargo, m.Options, m.DepartAt, m.ArriveAt).Scan(&m.ID); err != nil {
		return 0, err
	}
	return m.ID, schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "mission_arrive", m.ID, m.ArriveAt)
}
