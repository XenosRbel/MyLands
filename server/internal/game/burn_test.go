package game_test

import (
	"strconv"
	"testing"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

type burnRun struct {
	loot, burned map[string]int64
	stockBefore  map[string]int64
	stockAfter   map[string]int64
	foreignRows  int
	mission      *game.Mission
	e            *env
	def          player
}

// raid sends riders at an undefended city and reads the ledger of the mission.
func raid(t *testing.T, lootPct, burnPct int) burnRun {
	t.Helper()
	return raidWith(t, lootPct, burnPct, nil)
}

// raidWith is raid with a setup hook that runs before the attack is sent.
func raidWith(t *testing.T, lootPct, burnPct int, setup func(e *env, a, d player)) burnRun {
	t.Helper()
	e := newParamsEnv(t, func(p *pack.Params) { p.LootPct, p.BurnPct = lootPct, burnPct })
	a, d := e.player("att"), e.player("def")
	if setup != nil {
		setup(e, a, d)
	}
	e.setUnits(a, map[string]int64{"rider": 50})
	dx, dy := e.location(d)
	m := e.sendAttack(a, dx, dy, 50)
	e.clk.Set(m.ArriveAt.Add(-1))
	before := e.view(d).Resources
	e.clk.Set(m.ArriveAt)
	e.processAll()
	run := burnRun{loot: map[string]int64{}, burned: map[string]int64{}, stockBefore: before, stockAfter: e.view(d).Resources, mission: m, e: e, def: d}
	rows, err := e.s.DB.Query(ctx, `SELECT l.reason, en.resource_id, sum(en.amount) FROM resource_ledger l
		JOIN resource_ledger_entries en ON en.ledger_id=l.id WHERE l.ref=$1 AND l.player_id=$2 GROUP BY 1,2`, "mission:"+strconv.FormatInt(m.ID, 10), d.pid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var reason, res string
		var sum int64
		if err := rows.Scan(&reason, &res, &sum); err != nil {
			t.Fatal(err)
		}
		switch reason {
		case "plundered":
			run.loot[res] = -sum
		case "burned":
			run.burned[res] = -sum
		default:
			t.Fatalf("unexpected ledger reason %q", reason)
		}
	}
	run.foreignRows = e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1 AND player_id<>$2`, "mission:"+strconv.FormatInt(m.ID, 10), d.pid)
	return run
}

// ML-M08: burn = floor(10 % of the plunder), taken from the defender on top of the plunder,
// and credited to nobody (no clan warehouse, no attacker ledger row at arrival).
func TestBurnTakenFromDefenderAndCreditedToNobody(t *testing.T) {
	r := raid(t, 50, 10)
	if len(r.loot) == 0 {
		t.Fatal("expected a plunder")
	}
	for res, l := range r.loot {
		if want := l * 10 / 100; r.burned[res] != want {
			t.Fatalf("%s: loot %d burned %d, want %d", res, l, r.burned[res], want)
		}
	}
	if r.foreignRows != 0 {
		t.Fatalf("the burn must not be credited to anyone, %d foreign ledger rows", r.foreignRows)
	}
	for res, b := range r.burned {
		if b < 0 || r.loot[res]+b > r.stockBefore[res] {
			t.Fatalf("%s: loot %d + burn %d exceeds stock %d", res, r.loot[res], b, r.stockBefore[res])
		}
		if r.stockAfter[res] < 0 {
			t.Fatalf("%s: negative stock", res)
		}
	}
}

// When the plunder takes all the unprotected stock there is nothing left to burn.
func TestBurnNeverExceedsUnprotectedStock(t *testing.T) {
	r := raid(t, 100, 10)
	for res, l := range r.loot {
		if r.burned[res] != 0 && l+r.burned[res] > r.stockBefore[res] {
			t.Fatalf("%s: loot %d + burn %d exceeds stock %d", res, l, r.burned[res], r.stockBefore[res])
		}
	}
}

func TestNoBurnWhenUnset(t *testing.T) {
	r := raid(t, 50, 0)
	if len(r.loot) == 0 || len(r.burned) != 0 {
		t.Fatalf("loot %v burned %v", r.loot, r.burned)
	}
}
