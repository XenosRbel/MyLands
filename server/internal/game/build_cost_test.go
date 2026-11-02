package game_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// newTableCostEnv is newEnv with level tables for lumber (ML-M05, the free-building defect):
// level 2 costs wood, gold and 3 premium units, level 3 needs a crystal.
func newTableCostEnv(t *testing.T) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["crystals"] = []pack.CrystalType{{ID: "red", Tier: 1}}
	m["buildingTables"] = []pack.BuildingTable{{Building: "lumber", Levels: []pack.BuildingLevel{
		{Level: 1, Cost: pack.Amounts{"wood": 100}},
		{Level: 2, Cost: pack.Amounts{"wood": 400, "gold": 5, "gem": 3}, TimeSeconds: 120},
		{Level: 3, Cost: pack.Amounts{"wood": 500}, Crystals: pack.Amounts{"red": 1}},
	}}}
	b, _ := json.Marshal(m)
	p, err := pack.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	db := testutil.DB(t, "game")
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(db, clk, testutil.Logger())
	wid, err := s.CreateWorld(ctx, "test", "Test", p, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, clk: clk, world: wid, p: p}
}

func (e *env) lumberNext(p player) *game.NextStep {
	e.t.Helper()
	for _, b := range e.view(p).Buildings {
		if b.ID == "lumber" {
			return b.Next
		}
	}
	e.t.Fatal("no lumber")
	return nil
}

// The level table decides the cost (ML-M05). Premium units are paid from the wallet, not from the city stock.
func TestBuildCostComesFromLevelTableAndPearlsFromWallet(t *testing.T) {
	e := newTableCostEnv(t)
	a := e.player("tc1")
	e.give(a, pack.Amounts{"wood": 10000, "gold": 100})
	e.fundWallet(a, 10)
	before := e.view(a)
	gemBefore := before.Resources["gem"]
	if next := e.lumberNext(a); next.Cost["wood"] != 400 || next.Cost["gold"] != 5 || next.Cost["gem"] != 3 || !next.Affordable {
		t.Fatalf("next step %+v", next)
	}
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") })
	after := e.view(a)
	if d := before.Resources["wood"] - after.Resources["wood"]; d != 400 {
		t.Fatalf("wood spent %d, want 400", d)
	}
	if d := before.Resources["gold"] - after.Resources["gold"]; d != 5 {
		t.Fatalf("gold spent %d, want 5", d)
	}
	if after.Resources["gem"] != gemBefore {
		t.Fatal("premium units must not come from the city stock")
	}
	if e.walletBalance(a) != 7 {
		t.Fatalf("wallet %d, want 7", e.walletBalance(a))
	}
	if e.count(`SELECT count(*) FROM premium_ledger l JOIN premium_wallets w ON w.id=l.wallet_id WHERE w.account_id=$1 AND l.reason='service_spend' AND l.ref LIKE 'job:%' AND l.delta=-3`, a.acc) != 1 {
		t.Fatal("one build debit in the premium ledger expected")
	}
}

func TestBuildNeedsPearlsInTheWallet(t *testing.T) {
	e := newTableCostEnv(t)
	a := e.player("tc2")
	e.give(a, pack.Amounts{"wood": 10000, "gold": 100})
	e.fundWallet(a, 2) // the level costs 3
	if next := e.lumberNext(a); next.Affordable || next.Blocked != "premium" {
		t.Fatalf("next step %+v, want blocked premium", next)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }); code(err) != "insufficient_premium" {
		t.Fatalf("build with 2 of 3: %v", err)
	}
	if e.walletBalance(a) != 2 {
		t.Fatal("a refused build must not charge")
	}
	if e.view(a).Buildings == nil {
		t.Fatal("view")
	}
}

func TestCancelBuildRefundsPearlsToWallet(t *testing.T) {
	e := newTableCostEnv(t)
	a := e.player("tc3")
	e.give(a, pack.Amounts{"wood": 10000, "gold": 100})
	e.fundWallet(a, 10)
	job := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }).(*game.Job)
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.CancelJob(ci, job.ID) }); err != nil {
		t.Fatal(err)
	}
	refund := int64(3 * e.p.Params.CancelRefundPct / 100)
	if got := e.walletBalance(a); got != 7+refund {
		t.Fatalf("wallet %d, want %d (7 plus a refund of %d)", got, 7+refund, refund)
	}
	gem := e.view(a).Resources["gem"]
	if gem != 5 { // the start stock of the test pack is untouched
		t.Fatalf("city gem stock %d, want 5", gem)
	}
}

// Crystal costs block the order until crystals can be spent (slice B2).
func TestBuildWithCrystalCostIsBlocked(t *testing.T) {
	e := newTableCostEnv(t)
	a := e.player("tc4")
	e.give(a, pack.Amounts{"wood": 100000, "gold": 1000})
	e.setBuildings(a, map[string]int{"lumber": 2})
	next := e.lumberNext(a)
	if next.Blocked != "crystals" || next.Affordable || next.Crystals["red"] != 1 {
		t.Fatalf("next step %+v, want blocked crystals", next)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }); code(err) != "crystals_required" {
		t.Fatalf("build needing a crystal: %v", err)
	}
}

// ML-M05: the building time comes from the level table (120 s here) and the world speed divides it.
func TestBuildTimeComesFromLevelTable(t *testing.T) {
	e := newTableCostEnv(t)
	a := e.player("tc5")
	e.give(a, pack.Amounts{"wood": 10000, "gold": 100})
	e.fundWallet(a, 10)
	if next := e.lumberNext(a); next.Seconds != 120 {
		t.Fatalf("next step seconds %d, want 120", next.Seconds)
	}
	job := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }).(*game.Job)
	if d := job.FinishesAt.Sub(job.StartsAt); d != 120*time.Second {
		t.Fatalf("the job takes %v, want 2m0s", d)
	}
	e.clk.Advance(119 * time.Second)
	e.processAll()
	if e.view(a).City.Buildings["lumber"] != 1 {
		t.Fatal("the level must not be done before its time")
	}
	e.clk.Advance(2 * time.Second)
	e.processAll()
	if e.view(a).City.Buildings["lumber"] != 2 {
		t.Fatal("the level must be done after its time")
	}
}
