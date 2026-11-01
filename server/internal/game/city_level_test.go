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

// levelLayout puts every field on level 3 (cells 28..33) so the tests are deterministic.
func levelLayout() pack.CityLayout {
	return pack.CityLayout{
		StartCells: 22, CapitalCells: 51, MaxByLevel: []int{22, 27, 33, 38, 43}, ExtraCities: 2,
		LevelBuilding: "hall", FieldLevelWeights: []int{0, 0, 100, 0, 0}, ExpandCost: map[string]int64{"gold": 100},
	}
}

// foundSecondCity settles a second city and returns a player handle that targets it.
func foundSecondCity(t *testing.T, e *env, a player) player {
	t.Helper()
	e.setBuildings(a, map[string]int{"hall": 5})
	e.setUnits(a, map[string]int64{"settler": 2})
	ax, ay := e.location(a)
	var x, y int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id IS NULL AND city_id IS NULL AND terrain IN ('plains','forest')
		AND abs(x-$2) + abs(y-$3) BETWEEN 3 AND 6 ORDER BY x, y LIMIT 1`, e.world, ax, ay).Scan(&x, &y); err != nil {
		t.Fatal(err)
	}
	m := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "settle", X: x, Y: y, Units: map[string]int64{"settler": 1}, Cargo: pack.Amounts{}})
	}).(*game.Mission)
	e.clk.Set(m.ArriveAt)
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil })
	second := a
	if err := e.s.DB.QueryRow(ctx, `SELECT id FROM cities WHERE player_id=$1 AND NOT is_capital`, a.pid).Scan(&second.city); err != nil {
		t.Fatalf("second city not founded: %v", err)
	}
	return second
}

func (e *env) touch(p player) {
	e.t.Helper()
	e.mustCity(p, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil })
}

// ML-M01 P-006, P-007, P-020: a founded city copies its field; cells follow the central building level.
func TestFoundedCityStoresFieldAndCellsFollowLevel(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("lvl")
	var capLevel, capCells int
	e.s.DB.QueryRow(ctx, `SELECT field_level, field_cells FROM cities WHERE id=$1`, a.city).Scan(&capLevel, &capCells)
	if capLevel != 5 || capCells != 43 {
		t.Fatalf("existing and capital cities default to level 5 and 43 cells, got %d/%d", capLevel, capCells)
	}
	second := foundSecondCity(t, e, a)
	var fl, fc int
	if err := e.s.DB.QueryRow(ctx, `SELECT field_level, field_cells FROM cities WHERE id=$1`, second.city).Scan(&fl, &fc); err != nil {
		t.Fatal(err)
	}
	if fl != 3 || fc < 28 || fc > 33 {
		t.Fatalf("field %d/%d, want level 3 and 28..33 cells", fl, fc)
	}
	e.setBuildings(second, map[string]int{"hall": 1})
	e.touch(second)
	e.assertCityMirror(second.city, 22) // level 1 row is 22..22
	e.setBuildings(second, map[string]int{"hall": 3})
	e.touch(second)
	e.assertCityMirror(second.city, fc) // level 3 maximum is 33, the field cap is lower or equal
	e.setBuildings(second, map[string]int{"hall": 5})
	e.touch(second)
	e.assertCityMirror(second.city, fc) // the field caps the cells above level 3
	e.assertCityMirror(a.city, 51)      // the capital is not capped by a field
}

// ML-M01 P-008: the central building cannot rise above the field level of a non-capital city.
func TestHallUpgradeCappedByFieldLevel(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("cap")
	second := foundSecondCity(t, e, a)
	e.setBuildings(second, map[string]int{"hall": 3})
	e.give(second, pack.Amounts{"wood": 1000000, "gold": 1000000, "food": 1000000})
	if _, err := e.city(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "hall") }); code(err) != "city_level_limit" {
		t.Fatalf("want city_level_limit, got %v", err)
	}
	e.setBuildings(second, map[string]int{"hall": 2})
	e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "hall") })
}

// ML-M01: the city view exposes level and cell counts.
func TestCityViewExposesLevelAndCells(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("view")
	second := foundSecondCity(t, e, a)
	e.setBuildings(second, map[string]int{"hall": 2})
	v := e.view(second)
	if v.Level != 2 || v.FieldLevel != 3 || v.Cells != 27 || v.MaxCells != 43 {
		t.Fatalf("level %d field level %d cells %d max %d", v.Level, v.FieldLevel, v.Cells, v.MaxCells)
	}
	vc := e.view(a)
	if vc.Cells != 51 {
		t.Fatalf("capital cells %d", vc.Cells)
	}
}

func (e *env) goldOf(p player) int64 {
	e.t.Helper()
	return e.view(p).Resources["gold"]
}

func expand(e *env, p player) (any, error) {
	return e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.ExpandCity(ci) })
}

// ML-M01 P-010..P-013: one expansion adds one cell and pays the cost from the pool of all cities.
func TestExpandCityAddsCellAndPaysFromPool(t *testing.T) {
	e := newLayoutEnv(t, levelLayout()) // expandCost: 100 gold stands in for science
	a := e.player("exp")
	second := foundSecondCity(t, e, a)
	e.setBuildings(second, map[string]int{"hall": 1})
	e.give(second, pack.Amounts{"gold": 60})
	e.give(a, pack.Amounts{"gold": 80})
	out, err := expand(e, second)
	if err != nil {
		t.Fatal(err)
	}
	if v := out.(*game.CityView); v.Cells != 23 {
		t.Fatalf("cells after expansion %d", v.Cells)
	}
	e.assertCityMirror(second.city, 23)
	if g := e.goldOf(second); g != 0 {
		t.Fatalf("the issuing city pays first: %d gold left", g)
	}
	if g := e.goldOf(a); g != 40 {
		t.Fatalf("the capital pays the rest: %d gold left, want 40", g)
	}
	var science int
	e.s.DB.QueryRow(ctx, `SELECT science_cells FROM cities WHERE id=$1`, second.city).Scan(&science)
	if science != 1 {
		t.Fatalf("science_cells %d", science)
	}
}

func TestExpandCityRejections(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("rej")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"gold": 30})
	e.give(a, pack.Amounts{"gold": 40})
	if _, err := expand(e, second); code(err) != "insufficient_resources" {
		t.Fatalf("pool of 70 for a cost of 100: %v", err)
	}
	if g := e.goldOf(second) + e.goldOf(a); g != 70 {
		t.Fatalf("a refused expansion must not spend: %d gold left", g)
	}
	if _, err := expand(e, a); code(err) != "cells_at_maximum" {
		t.Fatalf("the capital is not expandable: %v", err)
	}
	e.give(second, pack.Amounts{"gold": 1000})
	e.exec(`UPDATE cities SET science_cells=21 WHERE id=$1`, second.city) // 22 + 21 reaches the 43 maximum
	if _, err := expand(e, second); code(err) != "cells_at_maximum" {
		t.Fatalf("at 43 cells: %v", err)
	}
	plain := newEnv(t) // a pack without cell rules
	b := plain.player("plain")
	if _, err := expand(plain, b); code(err) != "expansion_not_available" {
		t.Fatalf("pack without layout: %v", err)
	}
}

// ML-M01 race: several expansions at the last cell buy exactly one cell.
func TestConcurrentExpandAtLastCell(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("race")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"gold": 100000})
	e.exec(`UPDATE cities SET science_cells=20 WHERE id=$1`, second.city) // 42 cells: one more reaches 43
	e.setBuildings(second, map[string]int{"hall": 1})
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount := 0
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := expand(e, second)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				okCount++
			case "cells_at_maximum":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 {
		t.Fatalf("%d expansions succeeded, want 1", okCount)
	}
	e.assertCityMirror(second.city, 43)
}

func (e *env) softDelete(p player) {
	e.t.Helper()
	e.exec(`UPDATE cities SET deleted_at=now() WHERE id=$1`, p.city)
	e.exec(`UPDATE tiles SET city_id=NULL WHERE city_id=$1`, p.city)
}

// ML-M01 step 6: a soft-deleted city is not loaded, not addressable and does not count against the city limit.
func TestSoftDeletedCityIsIgnored(t *testing.T) {
	l := levelLayout()
	l.ExtraCities = 1
	e := newLayoutEnv(t, l)
	a := e.player("soft")
	second := foundSecondCity(t, e, a)
	ax, ay := e.location(a)
	var x, y int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id IS NULL AND city_id IS NULL AND terrain IN ('plains','forest')
		AND abs(x-$2) + abs(y-$3) BETWEEN 7 AND 10 ORDER BY x, y LIMIT 1`, e.world, ax, ay).Scan(&x, &y); err != nil {
		t.Fatal(err)
	}
	settle := func() error {
		_, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) {
			return c.SendMission(ci, game.MissionRequest{Kind: "settle", X: x, Y: y, Units: map[string]int64{"settler": 1}, Cargo: pack.Amounts{}})
		})
		return err
	}
	if err := settle(); code(err) != "city_limit" {
		t.Fatalf("limit reached with two cities: %v", err)
	}
	e.softDelete(second)
	if _, err := e.city(second, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil }); code(err) != "not_found" {
		t.Fatalf("a deleted city must be not_found: %v", err)
	}
	if err := settle(); err != nil {
		t.Fatalf("a deleted city must not count against the limit: %v", err)
	}
}

func (e *env) failedEvents() int {
	e.t.Helper()
	var n int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM game_events WHERE status='failed'`).Scan(&n)
	return n
}

// ML-M01 step 7: an attack on a city that is deleted before arrival turns back and blocks nobody (R-CON-6).
func TestArrivalAtDeletedCityTurnsBack(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	att, def := e.player("att7"), e.player("def7")
	e.setUnits(att, map[string]int64{"rider": 50})
	second := foundSecondCity(t, e, def)
	dx, dy := func() (int, int) {
		var x, y int
		e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, second.city).Scan(&x, &y)
		return x, y
	}()
	m := e.mustCity(att, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: dx, Y: dy, Units: map[string]int64{"rider": 10}})
	}).(*game.Mission)
	e.softDelete(second)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	e.clk.Advance(2 * m.ArriveAt.Sub(m.DepartAt))
	e.processAll()
	var outcome string
	e.s.DB.QueryRow(ctx, `SELECT coalesce(result->>'outcome','') FROM missions WHERE id=$1`, m.ID).Scan(&outcome)
	if outcome != "target_changed" {
		t.Fatalf("outcome %q, want target_changed", outcome)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if v := e.view(att); v.City.Units["rider"] != 50 {
		t.Fatalf("riders did not come home: %v", v.City.Units)
	}
	e.view(def) // the defender is not locked out
}

// ML-M01 step 7: finished jobs of a deleted city are cancelled, research survives (P-022).
func TestJobOfDeletedCityDoesNotBlockPlayer(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("job7")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 100000, "food": 100000, "gold": 100000})
	buildJob := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }).(*game.Job)
	e.softDelete(second)
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	var status string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, buildJob.ID).Scan(&status)
	if status != "cancelled" {
		t.Fatalf("build job of a deleted city: %q, want cancelled", status)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	e.view(a) // the owner is not locked out
}

// ML-M01 step 7: a mission returning to a deleted home city lands in the capital.
func TestMissionReturnToDeletedCityGoesToCapital(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a, d := e.player("ret7"), e.player("tgt7")
	second := foundSecondCity(t, e, a)
	e.setUnits(second, map[string]int64{"rider": 20})
	dx, dy := e.location(d)
	m := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: dx, Y: dy, Units: map[string]int64{"rider": 7}})
	}).(*game.Mission)
	before := e.view(a).City.Units["rider"]
	e.softDelete(second)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	e.clk.Advance(4 * m.ArriveAt.Sub(m.DepartAt))
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if got := e.view(a).City.Units["rider"]; got <= before {
		t.Fatalf("riders did not reach the capital: %d before, %d after", before, got)
	}
}

// ML-M01 step 7: cancelling an order of a deleted city does not panic; the escrow is lost with the city.
func TestCancelOrderOfDeletedCity(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("ord7")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 1000})
	o := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.PlaceOrder(ci, "wood", 100, "gold", 50) }).(*game.Order)
	e.softDelete(second)
	if _, err := e.pl(a, func(c game.PCtx) (any, error) { return c.CancelOrder(o.ID) }); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	var status string
	e.s.DB.QueryRow(ctx, `SELECT status FROM market_orders WHERE id=$1`, o.ID).Scan(&status)
	if status != "cancelled" {
		t.Fatalf("order status %q", status)
	}
}

// ML-M01 step 7, P-022: research queued in a city that is deleted before completion still applies to the player.
func TestResearchOfDeletedCityStillApplies(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("res7")
	second := foundSecondCity(t, e, a)
	e.setBuildings(second, map[string]int{"hall": 5, "barracks": 5, "lumber": 5})
	e.give(second, pack.Amounts{"wood": 1000000, "food": 1000000, "gold": 1000000})
	job := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Research(ci, "axes") }).(*game.Job)
	e.softDelete(second)
	e.clk.Advance(72 * time.Hour)
	e.processAll()
	var status string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&status)
	if failed := e.failedEvents(); status == "queued" || failed != 0 {
		t.Fatalf("research job %q, failed events %d", status, failed)
	}
	var lvl int
	e.s.DB.QueryRow(ctx, `SELECT coalesce((techs->>'axes')::int, 0) FROM players WHERE id=$1`, a.pid).Scan(&lvl)
	if lvl < 1 {
		t.Fatalf("axes level %d, want at least 1", lvl)
	}
}

// A pack without units and techs (mylands) must still give arrays, never null: clients call .slice() on them.
func TestCityViewArraysAreNeverNull(t *testing.T) {
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["units"], m["techs"], m["neutrals"], m["quests"] = []any{}, []any{}, []any{}, []any{}
	m["params"].(map[string]any)["settlerUnit"] = ""
	for _, b := range m["buildings"].([]any) { // buildings must not require a tech or unit that no longer exists
		delete(b.(map[string]any), "requires")
	}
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
	e := &env{t: t, s: s, clk: clk, world: wid, p: p}
	v := e.view(e.player("nonull"))
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	if err := json.Unmarshal(out, &generic); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"buildings", "techs", "units", "foreignTroops"} {
		if generic[key] == nil {
			t.Errorf("%q is null in the city view", key)
		}
	}
}
