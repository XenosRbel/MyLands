package game_test

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

type cityPos struct{ x, y int }

func (e *env) cityPositions() []cityPos {
	e.t.Helper()
	rows, err := e.s.DB.Query(ctx, `SELECT x, y FROM cities WHERE world_id=$1 ORDER BY id`, e.world)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []cityPos
	for rows.Next() {
		var c cityPos
		if err := rows.Scan(&c.x, &c.y); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// assertSpawnRules checks R-CITY-3: every capital is at Chebyshev distance >= 3
// from every other city and stands on a passable tile without a neutral.
func (e *env) assertSpawnRules() {
	e.t.Helper()
	cs := e.cityPositions()
	for i := range cs {
		for j := i + 1; j < len(cs); j++ {
			dx, dy := cs[i].x-cs[j].x, cs[i].y-cs[j].y
			if max(abs(dx), abs(dy)) < 3 {
				e.t.Fatalf("cities %v and %v are closer than 3 tiles", cs[i], cs[j])
			}
		}
		var terrain string
		var neutral *string
		if err := e.s.DB.QueryRow(ctx, `SELECT terrain, neutral_id FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, cs[i].x, cs[i].y).Scan(&terrain, &neutral); err != nil {
			e.t.Fatal(err)
		}
		if neutral != nil || terrain == "lake" {
			e.t.Fatalf("city %v stands on %s / neutral %v", cs[i], terrain, neutral)
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func TestSpawnKeepsSpacingForSequentialJoins(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 10; i++ {
		e.player(fmt.Sprintf("seq%d", i))
	}
	e.assertSpawnRules()
}

// A burst of simultaneous joins must still respect the spacing rule. Without a
// per-world lock two transactions can pick neighbouring tiles because neither
// sees the other's uncommitted city.
func TestSpawnKeepsSpacingForConcurrentJoins(t *testing.T) {
	e := newEnv(t)
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("burst%02d", i)
			sess, err := e.s.Register(ctx, name, "password123", name, time.Hour)
			if err != nil {
				errs <- err
				return
			}
			if _, err := e.s.Join(ctx, sess.Account.ID, e.world, "P_"+name, "human"); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		// world_full is acceptable on the small test map; spacing is not negotiable.
		if code(err) != "world_full" {
			t.Fatal(err)
		}
	}
	e.assertSpawnRules()
}

// D-27: a race that is postponed (disabled in the pack) cannot be chosen; an enabled race still can.
func TestJoinRejectsADisabledRace(t *testing.T) {
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["races"] = append(m["races"].([]any), map[string]any{"id": "orc", "name": map[string]any{"en": "Orc"}, "desc": map[string]any{"en": "x"},
		"modifiers": []any{}, "disabled": true})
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
	sess, err := s.Register(ctx, "dis1", "password123", "dis1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(ctx, sess.Account.ID, wid, "P_dis1", "orc"); code(err) != "race_unavailable" {
		t.Fatalf("a disabled race: %v", err)
	}
	if _, err := s.Join(ctx, sess.Account.ID, wid, "P_dis1", "human"); err != nil {
		t.Fatalf("an enabled race: %v", err)
	}
}
