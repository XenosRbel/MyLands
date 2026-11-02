package game_test

import (
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

// newProtectedGateEnv is the gate fixture with closed gates that protect (params.gate.protects).
func newProtectedGateEnv(t *testing.T) *env {
	return newGateEnvWithRules(t, &pack.GateRules{OpenSeconds: 300, CloseSeconds: 360, CloseSecondsByRace: map[string]int{"human": 120}, Protects: true})
}

func (e *env) openGate(p player) {
	e.t.Helper()
	e.mustCity(p, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, true) })
	e.clk.Advance(5 * time.Minute)
	if g := e.view(p).Gate; g.State != "open" {
		e.t.Fatalf("gate %q, want open", g.State)
	}
}

func (e *env) gateAttack(p player, x, y int) (*game.Mission, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: x, Y: y, Units: map[string]int64{"rider": 5}})
	})
	if err != nil {
		return nil, err
	}
	return out.(*game.Mission), nil
}

// T-037, CW-03 (P-056): a city with a closed gate cannot be attacked; an open gate can.
func TestClosedGateProtectsCityFromAttack(t *testing.T) {
	e := newProtectedGateEnv(t)
	a, b := e.player("gdef"), e.player("gatt")
	e.setUnits(b, map[string]int64{"rider": 20})
	e.openGate(b) // the attacker needs an open gate of its own
	ax, ay := e.location(a)
	if _, err := e.gateAttack(b, ax, ay); code(err) != "target_gate_closed" {
		t.Fatalf("attack on a closed gate: %v", err)
	}
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, true) })
	if _, err := e.gateAttack(b, ax, ay); code(err) != "target_gate_closed" {
		t.Fatalf("a gate that is still opening protects the city: %v", err)
	}
	e.clk.Advance(5 * time.Minute)
	if _, err := e.gateAttack(b, ax, ay); err != nil {
		t.Fatalf("attack on an open gate: %v", err)
	}
	// closing keeps the gate open for attacks until it is closed
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) })
	if g := e.view(a).Gate; g.State != "closing" {
		t.Fatalf("gate %q, want closing", g.State)
	}
	if _, err := e.gateAttack(b, ax, ay); err != nil {
		t.Fatalf("a closing gate is still open: %v", err)
	}
	e.clk.Advance(10 * time.Minute) // the human race closes in 120 seconds
	if g := e.view(a).Gate; g.State != "closed" {
		t.Fatalf("gate %q, want closed", g.State)
	}
	if _, err := e.gateAttack(b, ax, ay); code(err) != "target_gate_closed" {
		t.Fatalf("attack on a closed gate again: %v", err)
	}
}

// T-037: an attack on its way turns back when the gate is closed on arrival; nothing is fought.
func TestAttackInFlightTurnsBackWhenGateIsClosed(t *testing.T) {
	e := newProtectedGateEnv(t)
	a, b := e.player("gdef2"), e.player("gatt2")
	e.setUnits(b, map[string]int64{"rider": 20})
	e.openGate(a)
	e.openGate(b)
	ax, ay := e.location(a)
	m, err := e.gateAttack(b, ax, ay)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE cities SET gate_state='closed', gate_changes_at=NULL WHERE id=$1`, a.city) // the gate closed meanwhile
	e.exec(`DELETE FROM game_events WHERE kind='gate' AND ref_id=$1`, a.city)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if got := e.missionResult(m.ID, "outcome"); got != "gate_closed" {
		t.Fatalf("outcome %q, want gate_closed", got)
	}
	if e.count(`SELECT count(*) FROM reports WHERE kind='battle'`) != 0 {
		t.Fatal("no battle may happen at a closed gate")
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if got := e.view(b).City.Units["rider"]; got != 20 {
		t.Fatalf("riders home %d, want 20", got)
	}
}

// T-037, W-21: an open gate of the sender is needed for combat missions and city founding, not for other missions.
func TestOwnCombatMissionNeedsOpenGate(t *testing.T) {
	e := newProtectedGateEnv(t)
	a, b := e.player("gown"), e.player("gother")
	e.setUnits(a, map[string]int64{"rider": 20, "settler": 2})
	e.setBuildings(a, map[string]int{"hall": 5}) // room for a second city
	e.openGate(b)
	bx, by := e.location(b)
	if _, err := e.gateAttack(a, bx, by); code(err) != "gate_closed" {
		t.Fatalf("attack with a closed own gate: %v", err)
	}
	ax, ay := e.location(a)
	var sx, sy int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id IS NULL AND city_id IS NULL AND terrain IN ('plains','forest')
		AND abs(x-$2)+abs(y-$3) BETWEEN 3 AND 8 ORDER BY x, y LIMIT 1`, e.world, ax, ay).Scan(&sx, &sy); err != nil {
		t.Fatal(err)
	}
	_, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "settle", X: sx, Y: sy, Units: map[string]int64{"settler": 1}, Cargo: pack.Amounts{}})
	})
	if code(err) != "gate_closed" {
		t.Fatalf("city founding with a closed own gate: %v", err)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "scout", X: bx, Y: by, Units: map[string]int64{"rider": 1}})
	}); code(err) == "gate_closed" {
		t.Fatal("scouting does not need an open gate")
	}
	e.openGate(a)
	if _, err := e.gateAttack(a, bx, by); err != nil {
		t.Fatalf("attack with an open own gate: %v", err)
	}
}

// A pack without gate rules keeps the old behaviour: no gate checks at all.
func TestNoGateRulesMeansNoGateChecks(t *testing.T) {
	e := newGateEnv(t) // gate rules without protects: gates only change state
	a, b := e.player("ngat"), e.player("ndef")
	e.setUnits(a, map[string]int64{"rider": 20})
	bx, by := e.location(b)
	if _, err := e.gateAttack(a, bx, by); err != nil {
		t.Fatalf("attack without gate rules: %v", err)
	}
}
