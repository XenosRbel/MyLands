package game_test

import (
	"testing"
	"time"

	"realmforge/server/internal/game"
)

func (e *env) territory(p player, x, y int) game.Territory {
	e.t.Helper()
	out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.Territories() })
	if err != nil {
		e.t.Fatal(err)
	}
	for _, tr := range out.([]game.Territory) {
		if tr.X == x && tr.Y == y {
			return tr
		}
	}
	e.t.Fatalf("no territory at %d:%d", x, y)
	return game.Territory{}
}

// ML-M02 slice 11g: the territory list shows the cells of an estate, its start buildings, caps and queued orders.
func TestTerritoryShowsTheCellsOfAnEstate(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ev1")
	x, y := heldEstate(t, e, a, "pit")
	tr := e.territory(a, x, y)
	if tr.Estate == nil {
		t.Fatal("an estate territory must carry the estate view")
	}
	var level int
	e.s.DB.QueryRow(ctx, `SELECT level FROM estates WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&level)
	if want := []int{6, 8, 10, 12, 14}[level-1]; len(tr.Estate.Cells) != want || tr.Estate.Kind != "pit" || tr.Estate.Level != level {
		t.Fatalf("estate view %+v, want %d cells at level %d", tr.Estate, want, level)
	}
	if len(tr.Estate.Allowed) != 2 || tr.Estate.Allowed[0] != "farm" || tr.Estate.Allowed[1] != "lumber" {
		t.Fatalf("allowed %v", tr.Estate.Allowed)
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	if c := e.territory(a, x, y).Estate.Cells[0]; c.Building != "" || c.Reserved != "lumber" || c.ReservedLevel != 1 || c.Cap != 3 {
		t.Fatalf("cell under construction %+v", c)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if c := e.territory(a, x, y).Estate.Cells[0]; c.Building != "lumber" || c.Level != 1 || c.Reserved != "" || c.Start {
		t.Fatalf("built cell %+v", c)
	}
}

func TestTerritoryShowsTheStartBuildingOfAMine(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ev2")
	x, y := heldEstate(t, e, a, "quarry")
	cells := e.territory(a, x, y).Estate.Cells
	if len(cells) != 1 || cells[0].Building != "hall" || cells[0].Level != 1 || !cells[0].Start || cells[0].Cap != 3 {
		t.Fatalf("mine cells %+v", cells)
	}
}

func TestEveryEstateTerritoryHasItsView(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ev3")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstateOf("quarry", a)
	e.occupyEstate(a, x, y)
	for _, tr := range func() []game.Territory {
		out, _ := e.pl(a, func(c game.PCtx) (any, error) { return c.Territories() })
		return out.([]game.Territory)
	}() {
		if tr.Estate == nil {
			t.Fatalf("territory %d:%d has no estate view", tr.X, tr.Y)
		}
	}
}
