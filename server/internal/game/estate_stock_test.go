package game_test

import (
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func (e *env) pending(p player, x, y int) pack.Amounts {
	e.t.Helper()
	out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.Territories() })
	if err != nil {
		e.t.Fatal(err)
	}
	for _, t := range out.([]game.Territory) {
		if t.X == x && t.Y == y {
			return t.Pending
		}
	}
	e.t.Fatalf("no territory at (%d,%d)", x, y)
	return nil
}

func (e *env) collect(p player, x, y int) (pack.Amounts, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.Collect(ci, x, y) })
	if err != nil {
		return nil, err
	}
	return out.(pack.Amounts), nil
}

// ML-M02 slice 9: an owned estate accrues its own stock lazily (quarry: 264 wood per hour in the test pack).
func TestEstateStockAccruesLazilyAndCollects(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("stk9")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	e.give(a, pack.Amounts{"wood": 0})
	e.clk.Advance(time.Hour)
	if got := e.pending(a, x, y)["wood"]; got != 264 {
		t.Fatalf("pending after 1 hour: %d, want 264", got)
	}
	before := e.view(a).Resources["wood"] // the city produces wood too: compare at the same instant
	got, err := e.collect(a, x, y)
	if err != nil || got["wood"] != 264 {
		t.Fatalf("collect: %v %v, want 264 wood", got, err)
	}
	if v := e.view(a).Resources["wood"]; v != before+264 {
		t.Fatalf("city wood %d, want %d", v, before+264)
	}
	if got := e.pending(a, x, y)["wood"]; got != 0 {
		t.Fatalf("pending after collect: %d", got)
	}
	if e.count(`SELECT count(*) FROM resource_ledger WHERE player_id=$1 AND reason='estate_yield'`, a.pid) != 1 {
		t.Fatal("the collected stock must be in the ledger")
	}
	e.clk.Advance(30 * time.Minute)
	if got := e.pending(a, x, y)["wood"]; got != 132 {
		t.Fatalf("pending after half an hour more: %d, want 132", got)
	}
}

func TestEstateStockStopsAtCapHours(t *testing.T) {
	e := newEstateEnv(t) // territoryYieldCapHours defaults to 24
	a := e.player("cap9")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	e.clk.Advance(100 * time.Hour)
	if got := e.pending(a, x, y)["wood"]; got != 264*24 {
		t.Fatalf("pending after 100 hours: %d, want %d", got, 264*24)
	}
}

// ML-M02 slice 9 (P-055): the stock starts empty for a new owner, so a capture does not hand over the old stock.
func TestEstateStockResetsOnCapture(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own9"), e.player("att9")
	x, y, _ := setupHeldEstate(t, e, a, b)
	e.clk.Advance(10 * time.Hour)
	if got := e.pending(a, x, y)["wood"]; got != 2640 {
		t.Fatalf("pending before capture: %d, want 2640", got)
	}
	e.view(b) // settle the city first: unpaid riders desert during the 10 hours
	e.setUnits(b, map[string]int64{"rider": 300})
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if got := e.missionResult(m.ID, "captured"); got != "true" {
		t.Fatalf("captured %q", got)
	}
	if got := e.pending(b, x, y)["wood"]; got > 5 {
		t.Fatalf("the new owner starts with an empty stock, got %d wood", got)
	}
	if _, err := e.collect(a, x, y); code(err) != "not_owner" {
		t.Fatalf("the old owner cannot collect: %v", err)
	}
}
