package game_test

import (
	"testing"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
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
