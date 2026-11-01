package game_test

import (
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

func newGateEnv(t *testing.T) *env {
	return newGateEnvWithRules(t, &pack.GateRules{
		OpenSeconds:        300,
		CloseSeconds:       360,
		CloseSecondsByRace: map[string]int{"human": 120},
	})
}

func newGateEnvWithRules(t *testing.T, rules *pack.GateRules) *env {
	t.Helper()
	db := testutil.DB(t, "gates")
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(db, clk, testutil.Logger())
	p, err := pack.LoadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	p.Params.Gate = rules
	p, err = pack.Build(p.Pack)
	if err != nil {
		t.Fatal(err)
	}
	wid, err := s.CreateWorld(ctx, "gates", "Gates", p, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, clk: clk, world: wid, p: p}
}

func TestGateTransitionsAreScheduledAndServerAuthoritative(t *testing.T) {
	e := newGateEnv(t)
	a := e.player("gate_owner")
	if got := e.view(a).Gate; got == nil || got.State != "closed" || got.ChangesAt != nil {
		t.Fatalf("initial gate: %+v", got)
	}

	opening := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, true) }).(*game.GateView)
	if opening.State != "opening" || opening.ChangesAt == nil || !opening.ChangesAt.Equal(e.clk.Now().Add(5*time.Minute)) {
		t.Fatalf("opening: %+v", opening)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) }); code(err) != "gate_transition_in_progress" {
		t.Fatalf("reverse pending transition: %v", err)
	}

	e.clk.Advance(5 * time.Minute)
	if got := e.view(a).Gate; got.State != "open" || got.ChangesAt != nil {
		t.Fatalf("opened: %+v", got)
	}

	closing := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) }).(*game.GateView)
	if closing.State != "closing" || closing.ChangesAt == nil || !closing.ChangesAt.Equal(e.clk.Now().Add(2*time.Minute)) {
		t.Fatalf("race close duration: %+v", closing)
	}
	e.clk.Advance(2 * time.Minute)
	if got := e.view(a).Gate; got.State != "closed" || got.ChangesAt != nil {
		t.Fatalf("closed: %+v", got)
	}

	var done int
	if err := e.s.DB.QueryRow(ctx, `SELECT count(*) FROM game_events WHERE player_id=$1 AND kind='gate' AND status='done'`, a.pid).Scan(&done); err != nil || done != 2 {
		t.Fatalf("gate events done=%d err=%v", done, err)
	}
}

func TestPackWithoutGateRulesHasNoGateCommand(t *testing.T) {
	e := newGateEnvWithRules(t, nil)
	a := e.player("no_gate")
	if e.view(a).Gate != nil {
		t.Fatal("legacy pack must not expose gate state")
	}
	_, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, true) })
	if code(err) != "gate_not_available" {
		t.Fatalf("unexpected error: %v", err)
	}
}
