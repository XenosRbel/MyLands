package game_test

import "testing"

// The kingdom map labels a city with the level of its central building, like "Name [5]" in the original (T-042).
func TestMapShowsTheLevelOfTheCityHall(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("mapl")
	e.setBuildings(a, map[string]int{"hall": 4})
	e.touch(a)
	x, y := e.location(a)
	tiles, err := e.s.Map(ctx, e.s.DB, e.world, x, y, 1, 1, e.clk.Now())
	if err != nil || len(tiles) != 1 {
		t.Fatalf("tiles %v err %v", tiles, err)
	}
	if tiles[0].CityLevel == nil || *tiles[0].CityLevel != 4 {
		t.Fatalf("city level %v, want 4", tiles[0].CityLevel)
	}
	empty, err := e.s.Map(ctx, e.s.DB, e.world, x+1, y, 1, 1, e.clk.Now())
	if err != nil || len(empty) != 1 || empty[0].CityLevel != nil {
		t.Fatalf("a tile without a city must have no level: %v %v", empty, err)
	}
}
