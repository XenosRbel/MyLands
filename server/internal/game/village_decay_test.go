package game_test

import (
	"math"
	"testing"
	"time"

	"realmforge/server/internal/game"
)

// The race of the test players closes the gate in 120 s and opening takes 300 s (minimal pack).
const (
	closeTime = 120 * time.Second
	openTime  = 300 * time.Second
	decayDays = 8 * 24 * time.Hour // 100 points; the pack says decaySeconds 691200
)

func (e *env) closeGate(a player) {
	e.t.Helper()
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) })
	e.clk.Advance(closeTime)
	e.processAll()
}

func (e *env) reopenGate(a player) {
	e.t.Helper()
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, true) })
	e.clk.Advance(openTime)
	e.processAll()
}

func (e *env) durability(a player, village, cell int) int {
	e.t.Helper()
	return e.view(a).Villages[village].Cells[cell].Durability
}

// villageWithLumber builds a village lumber and waits until it stands.
func villageWithLumber(e *env, a player) {
	e.t.Helper()
	if _, err := buildVillage(e, a, 0, 0, "lumber"); err != nil {
		e.t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
}

// P-068: a closed gate wears the building down in a straight line, 100 points in 8 days.
func TestClosedGateWearsVillageBuildingsLinearly(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd1")
	villageWithLumber(e, a)
	if d := e.durability(a, 0, 0); d != 100 {
		t.Fatalf("a new building has %d", d)
	}
	e.closeGate(a)
	if d := e.durability(a, 0, 0); d != 100 {
		t.Fatalf("at the moment the gate is shut: %d", d)
	}
	e.clk.Advance(decayDays / 2)
	if d := e.durability(a, 0, 0); d != 50 {
		t.Fatalf("after four days: %d, want 50", d)
	}
	e.clk.Advance(decayDays / 4)
	if d := e.durability(a, 0, 0); d != 25 {
		t.Fatalf("after six days: %d, want 25", d)
	}
}

// P-068: opening the gate stops the wear; the value stays and the output follows the durability (P-069).
func TestOpeningTheGateFreezesTheWearAndScalesTheOutput(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd2")
	villageWithLumber(e, a)
	full := e.view(a).Rates.Gross["wood"]
	e.closeGate(a)
	e.clk.Advance(decayDays / 4) // 25 points
	e.reopenGate(a)              // the wear runs 300 s more during "opening"
	d := e.durability(a, 0, 0)
	if d < 73 || d > 75 {
		t.Fatalf("durability after reopening: %d, want 74 or 75", d)
	}
	e.clk.Advance(5 * 24 * time.Hour)
	if got := e.durability(a, 0, 0); got != d {
		t.Fatalf("the wear must stop with an open gate: %d -> %d", d, got)
	}
	city := full - 100*1.3*1.1 // the city lumber alone
	want := city + 100*1.3*1.1*float64(d)/100
	if got := e.view(a).Rates.Gross["wood"]; math.Abs(got-want) > 0.01 {
		t.Fatalf("wood rate %.2f, want %.2f at durability %d", got, want, d)
	}
	if n := e.count(`SELECT count(*) FROM village_buildings WHERE city_id=$1 AND decay_since IS NOT NULL`, a.city); n != 0 {
		t.Fatalf("%d rows still wear after the gate opened", n)
	}
}

// A second closing continues from the saved value.
func TestSecondClosingContinuesFromTheSavedValue(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd3")
	villageWithLumber(e, a)
	e.closeGate(a)
	e.clk.Advance(decayDays / 4)
	e.reopenGate(a)
	d := e.durability(a, 0, 0)
	e.clk.Advance(time.Hour)
	e.closeGate(a)
	e.clk.Advance(decayDays / 4)
	if got := e.durability(a, 0, 0); got < d-26 || got > d-24 {
		t.Fatalf("after the second wear of 25 points: %d, want about %d", got, d-25)
	}
}

// P-070: at zero the building vanishes at the predicted time. The cell and the deposit stay.
func TestWornBuildingVanishesAtZero(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd4")
	villageWithLumber(e, a)
	e.closeGate(a)
	e.clk.Advance(decayDays - time.Minute)
	e.processAll()
	if len(e.villageRows(a.city)) != 1 {
		t.Fatal("the building must stand one minute before the end")
	}
	e.clk.Advance(2 * time.Minute)
	e.processAll()
	if len(e.villageRows(a.city)) != 0 {
		t.Fatalf("the worn building stays: %v", e.villageRows(a.city))
	}
	if c := e.view(a).Villages[0].Cells[0]; c.Building != "" || c.Deposit != "wood" {
		t.Fatalf("cell %+v: free, deposit kept", c)
	}
	if n := e.count(`SELECT count(*) FROM notifications WHERE player_id=$1 AND kind='village_ruin'`, a.pid); n != 1 {
		t.Fatalf("%d ruin notifications, want 1", n)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "gate_not_open" {
		t.Fatalf("rebuilding needs an open gate: %v", err)
	}
}

// A stale or repeated ruin event changes nothing.
func TestStaleRuinEventDoesNothing(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd5")
	villageWithLumber(e, a)
	e.closeGate(a)
	e.clk.Advance(decayDays / 2)
	e.reopenGate(a) // the ruin event of the first wear is stale now
	d := e.durability(a, 0, 0)
	e.exec(`UPDATE game_events SET status='pending', due_at=$1 WHERE kind='village_ruin'`, e.clk.Now()) // replay it
	e.clk.Advance(time.Minute)
	e.processAll()
	if got := e.durability(a, 0, 0); got != d || len(e.villageRows(a.city)) != 1 {
		t.Fatalf("a stale ruin event changed the building: %d -> %d, rows %v", d, got, e.villageRows(a.city))
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// A ruin event that fires early (rounding, changed speed) plans itself again for the right time.
func TestEarlyRuinEventIsPlannedAgain(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vd6")
	villageWithLumber(e, a)
	e.closeGate(a)
	e.exec(`UPDATE game_events SET due_at=$1 WHERE kind='village_ruin' AND status='pending'`, e.clk.Now().Add(time.Hour))
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	if len(e.villageRows(a.city)) != 1 {
		t.Fatal("an early event must not destroy the building")
	}
	if n := e.count(`SELECT count(*) FROM game_events WHERE kind='village_ruin' AND status='pending'`); n != 1 {
		t.Fatalf("%d pending ruin events, want 1 planned again", n)
	}
	e.clk.Advance(decayDays)
	e.processAll()
	if len(e.villageRows(a.city)) != 0 {
		t.Fatal("the building must vanish at the real end")
	}
}
