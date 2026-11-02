package game_test

import (
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// newTerraformEnv uses barracks as the Terraformer: level 1 frees a dead cell in 3600 s, level 2 in 600 s.
func newTerraformEnv(t *testing.T, kinds map[string]int) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	l := kindLayout(8, kinds)
	l.TerraformBuilding = "barracks"
	l.DepositBuildings = map[string]string{"lumber": "wood"}
	m["params"].(map[string]any)["cityLayout"] = l
	m["buildingTables"] = []pack.BuildingTable{{Building: "barracks", Levels: []pack.BuildingLevel{
		{Level: 1, Effects: map[string]pack.Num{"terraformSeconds": {Base: 3600}}},
		{Level: 2, Effects: map[string]pack.Num{"terraformSeconds": {Base: 600}}},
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

func terraform(e *env, p player) (*game.TerraformResult, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.Terraform(ci) })
	if err != nil {
		return nil, err
	}
	return out.(*game.TerraformResult), nil
}

func (e *env) deadCells(city int64) int {
	return e.count(`SELECT count(*) FROM city_cells WHERE city_id=$1 AND obstacle_kind='dead'`, city)
}

// P-063, CW-10: the Terraformer frees one dead cell after its time; one operation at a time.
func TestTerraformFreesADeadCellAfterItsTime(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 2})
	a := e.player("tf1")
	e.setBuildings(a, map[string]int{"barracks": 1})
	e.touch(a)
	if e.deadCells(a.city) != 2 {
		t.Fatalf("setup: %d dead cells", e.deadCells(a.city))
	}
	res, err := terraform(e, a)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Until.Equal(e.clk.Now().Add(time.Hour)) {
		t.Fatalf("until %v, want one hour from now", res.Until)
	}
	if res.CellIndex < 0 {
		t.Fatal("a cell must be chosen")
	}
	e.clk.Advance(3599 * time.Second)
	e.processAll()
	if e.deadCells(a.city) != 2 {
		t.Fatal("the cell must stay dead until the time has passed")
	}
	e.clk.Advance(2 * time.Second)
	e.processAll()
	if e.deadCells(a.city) != 1 {
		t.Fatalf("%d dead cells after the first operation, want 1", e.deadCells(a.city))
	}
	if _, err := terraform(e, a); err != nil {
		t.Fatalf("the next operation: %v", err)
	}
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	if e.deadCells(a.city) != 0 {
		t.Fatalf("%d dead cells after two operations", e.deadCells(a.city))
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	e.assertCityMirror(a.city, 8)
}

func TestTerraformRefusals(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 1})
	a := e.player("tf2")
	e.touch(a)
	if _, err := terraform(e, a); code(err) != "terraformer_required" {
		t.Fatalf("without the building: %v", err)
	}
	e.setBuildings(a, map[string]int{"barracks": 1})
	if _, err := terraform(e, a); err != nil {
		t.Fatal(err)
	}
	if _, err := terraform(e, a); code(err) != "terraform_busy" {
		t.Fatalf("a second operation at once: %v", err)
	}
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	if _, err := terraform(e, a); code(err) != "no_dead_cell" {
		t.Fatalf("no dead cell left: %v", err)
	}
}

func TestTerraformerLevelTwoIsFaster(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 1})
	a := e.player("tf3")
	e.setBuildings(a, map[string]int{"barracks": 2})
	e.touch(a)
	res, err := terraform(e, a)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Until.Equal(e.clk.Now().Add(10 * time.Minute)) {
		t.Fatalf("until %v, want ten minutes from now", res.Until)
	}
}

// Race: several orders at once start exactly one operation.
func TestConcurrentTerraformStartsOne(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 3})
	a := e.player("tf4")
	e.setBuildings(a, map[string]int{"barracks": 1})
	e.touch(a)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := terraform(e, a)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				ok++
			case "terraform_busy":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d operations started, want 1", ok)
	}
	if n := e.count(`SELECT count(*) FROM city_cells WHERE city_id=$1 AND terraform_until IS NOT NULL`, a.city); n != 1 {
		t.Fatalf("%d cells under operation, want 1", n)
	}
}

// The completion event is idempotent: a repeat or a stale event changes nothing and fails nothing.
func TestTerraformCompletionIsIdempotent(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 2})
	a := e.player("tf5")
	e.setBuildings(a, map[string]int{"barracks": 1})
	e.touch(a)
	if _, err := terraform(e, a); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	e.exec(`UPDATE game_events SET status='pending' WHERE kind='terraform'`) // replay the event
	e.processAll()
	if e.deadCells(a.city) != 1 {
		t.Fatalf("%d dead cells, want 1", e.deadCells(a.city))
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// The view shows the end time of the cell under operation.
func TestCityViewShowsTerraformUntil(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 1})
	a := e.player("tf6")
	e.setBuildings(a, map[string]int{"barracks": 1})
	e.touch(a)
	res, err := terraform(e, a)
	if err != nil {
		t.Fatal(err)
	}
	cell := e.view(a).Plan[res.CellIndex]
	if cell.Kind != "dead" || cell.TerraformUntil == nil || !cell.TerraformUntil.Equal(res.Until) {
		t.Fatalf("cell %+v, want a dead cell with the end time %v", cell, res.Until)
	}
}

// A terraform event that fires before the end time must not free the cell (defensive guard of the handler).
func TestTerraformEarlyEventDoesNothing(t *testing.T) {
	e := newTerraformEnv(t, map[string]int{"dead": 1})
	a := e.player("tf7")
	e.setBuildings(a, map[string]int{"barracks": 1})
	e.touch(a)
	if _, err := terraform(e, a); err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE game_events SET due_at=$1 WHERE kind='terraform'`, e.clk.Now())
	e.clk.Advance(time.Minute)
	e.processAll()
	if e.deadCells(a.city) != 1 {
		t.Fatal("an early event must not free the cell")
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}
