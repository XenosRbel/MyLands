package game

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/rules"
)

// Repair of a village building (ML-M02 slice 15c, GAME_RULES R-CITY-11, PROPOSED P-071).

// RepairVillage orders the repair of a damaged village building. The price and the time are those of the current
// level × the missing share × repairPct. The order is paid at once, shares the build queue and reserves the cell.
// Only an open gate allows it, because a shut gate keeps wearing the building.
func (c *pctx) RepairVillage(ci *City, village, cell int) (*Job, error) {
	vp := c.p.Params.Villages
	if vp == nil {
		return nil, rule("villages_unavailable", "this pack has no villages")
	}
	if village < 0 || village >= vp.Count || cell < 0 || cell >= len(vp.Cells) {
		return nil, rule("village_out_of_range", "no such village cell")
	}
	var id string
	var level, dur int
	err := c.tx.QueryRow(c.ctx, `SELECT building_id, level, durability FROM village_buildings WHERE city_id=$1 AND village=$2 AND cell=$3 FOR UPDATE`,
		ci.ID, village, cell).Scan(&id, &level, &dur)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, rule("village_cell_empty", "nothing stands on this cell")
	}
	if err != nil {
		return nil, err
	}
	if c.p.Params.Gate != nil && ci.GateState != "open" {
		return nil, rule("gate_not_open", "open the gate to repair a village building")
	}
	if dur >= 100 {
		return nil, rule("repair_not_needed", "the building is intact")
	}
	var queued int
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM jobs WHERE city_id=$1 AND village=$2 AND village_cell=$3 AND status='queued'`, ci.ID, village, cell).Scan(&queued); err != nil {
		return nil, err
	}
	if queued > 0 {
		return nil, rule("cell_occupied", "the cell has an order in the queue")
	}
	jobs, err := c.openJobs(ci.ID, "build")
	if err != nil {
		return nil, err
	}
	if len(jobs) >= c.p.Params.BuildQueueMax {
		return nil, rule("queue_full", "queue is full")
	}
	b := c.p.Building(id)
	if b == nil {
		return nil, fmt.Errorf("village building %q is not in the pack", id)
	}
	n := c.buildStepAt(ci, b, level-1, jobs) // the quote of the current level
	if n == nil {
		return nil, fmt.Errorf("village building %q has no level %d", id, level)
	}
	cost, secs := rules.RepairCost(n.Cost, dur, vp.RepairPct), rules.RepairSeconds(n.Seconds, dur, vp.RepairPct)
	res, premium := c.splitPremium(cost)
	if !rules.CanAfford(ci.Res, res) {
		e := rule("insufficient_resources", "not enough resources")
		e.Details = map[string]any{"missing": rules.Missing(ci.Res, res)}
		return nil, e
	}
	if bal, err := c.premiumBalance(); err != nil {
		return nil, err
	} else if bal < premium {
		return nil, rule("insufficient_premium", "not enough pearls in the wallet")
	}
	if err := c.spend(ci, res, "repair", fmt.Sprintf("village:%d:%d:%s:%d", village, cell, id, level)); err != nil {
		return nil, err
	}
	j, err := c.insertJob(ci, "build", id, level, 1, cost, queueEnd(c.now, jobs), secs)
	if err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET village=$2, village_cell=$3, repair=true WHERE id=$1`, j.ID, village, cell); err != nil {
		if pgCode(err) == "23505" {
			return nil, rule("cell_occupied", "the cell is taken")
		}
		return nil, err
	}
	j.Village, j.VillageCell, j.Repair = &village, &cell, true
	if premium > 0 {
		if err := c.debitPremium(premium, fmt.Sprintf("job:%d", j.ID)); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// completeVillageRepair makes the building whole (idempotent).
func (c *pctx) completeVillageRepair(ci *City, j *Job) error {
	if _, err := c.tx.Exec(c.ctx, `UPDATE village_buildings SET durability=100 WHERE city_id=$1 AND village=$2 AND cell=$3 AND building_id=$4`,
		ci.ID, *j.Village, *j.VillageCell, j.Item); err != nil {
		return err
	}
	return c.refreshVillages(ci)
}
