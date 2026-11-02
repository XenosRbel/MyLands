package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func buildEstate(e *env, p player, x, y, cell int, building string) (*game.Job, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.BuildEstate(ci, x, y, cell, building) })
	if err != nil {
		return nil, err
	}
	return out.(*game.Job), nil
}

// heldEstate lets the player occupy the nearest estate of a kind and gives the city what a building costs.
func heldEstate(t *testing.T, e *env, p player, kind string) (int, int) {
	t.Helper()
	e.setUnits(p, map[string]int64{"spear": 20})
	x, y := e.nearestEstateOf(kind, p)
	e.occupyEstate(p, x, y)
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, p.pid) != 1 {
		t.Fatal("setup: the player must own the estate")
	}
	e.give(p, pack.Amounts{"wood": 900, "food": 900, "gold": 9000})
	return x, y
}

func (e *env) estateCell(x, y, cell int) (string, int) {
	e.t.Helper()
	var b string
	var l int
	err := e.s.DB.QueryRow(ctx, `SELECT b.building_id, b.level FROM estate_buildings b JOIN estates s ON s.id=b.estate_id WHERE s.world_id=$1 AND s.x=$2 AND s.y=$3 AND s.status='active' AND b.cell_index=$4`, e.world, x, y, cell).Scan(&b, &l)
	if err != nil {
		return "", 0
	}
	return b, l
}

// ML-M02 slice 11: a building is ordered on a cell of an owned estate, paid by the city, and stands there when done.
func TestBuildOnAPitCell(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb1")
	x, y := heldEstate(t, e, a, "pit")
	cityLumber := e.view(a).City.Buildings["lumber"]
	before := e.view(a).Resources["wood"]
	job, err := buildEstate(e, a, x, y, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	if job.EstateCell == nil || *job.EstateCell != 0 || job.Level != 1 || job.Village != nil || job.CellIndex != nil {
		t.Fatalf("job %+v", job)
	}
	if after := e.view(a).Resources["wood"]; after >= before {
		t.Fatalf("wood %d -> %d: the order must be paid", before, after)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if b, l := e.estateCell(x, y, 0); b != "lumber" || l != 1 {
		t.Fatalf("cell 0 holds %q level %d", b, l)
	}
	if got := e.view(a).City.Buildings["lumber"]; got != cityLumber {
		t.Fatalf("the city lumber went %d -> %d: an estate building is not a city building", cityLumber, got)
	}
	for want := 2; want <= 3; want++ { // the cap of the pit lumber is 3
		if _, err := buildEstate(e, a, x, y, 0, "lumber"); err != nil {
			t.Fatalf("level %d: %v", want, err)
		}
		e.clk.Advance(time.Hour)
		e.processAll()
		if _, l := e.estateCell(x, y, 0); l != want {
			t.Fatalf("level %d, want %d", l, want)
		}
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); code(err) != "max_level" {
		t.Fatalf("above the cap: %v", err)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

func TestEstateBuildRefusals(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("eb2"), e.player("eb2x")
	x, y := heldEstate(t, e, a, "pit")
	if _, err := buildEstate(e, a, x, y, 1, "farm"); err != nil { // fills cell 1
		t.Fatal(err)
	}
	var level int
	e.s.DB.QueryRow(ctx, `SELECT level FROM estates WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&level)
	cells := []int{6, 8, 10, 12, 14}[level-1]
	for name, tc := range map[string]struct {
		x, y, cell int
		building   string
		by         player
		want       string
	}{
		"unknown building":        {x, y, 0, "nope", a, "invalid_request"},
		"building not allowed":    {x, y, 0, "hall", a, "building_not_for_estate"},
		"defensive building":      {x, y, 0, "barracks", a, "building_not_for_estate"},
		"cell below":              {x, y, -1, "lumber", a, "estate_cell_out_of_range"},
		"cell above the level":    {x, y, cells, "lumber", a, "estate_cell_out_of_range"},
		"another building there":  {x, y, 1, "lumber", a, "cell_occupied"},
		"not the owner":           {x, y, 0, "lumber", b, "not_owner"},
		"a tile without an owner": {x + 1, y, 0, "lumber", a, "not_owner"},
	} {
		if _, err := buildEstate(e, tc.by, tc.x, tc.y, tc.cell, tc.building); code(err) != tc.want {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); code(err) != "cell_occupied" {
		t.Fatalf("an order is queued on the cell: %v", err)
	}
}

// W-06: a mine gets no new building; only its start building may be upgraded, up to the cap.
func TestMineAllowsOnlyUpgradingItsStartBuilding(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb3")
	x, y := heldEstate(t, e, a, "quarry")
	if _, err := buildEstate(e, a, x, y, 1, "lumber"); code(err) != "estate_cell_out_of_range" {
		t.Fatalf("a new building in a mine: %v", err)
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); code(err) != "cell_occupied" {
		t.Fatalf("another building over the start building: %v", err)
	}
	for want := 2; want <= 3; want++ {
		if _, err := buildEstate(e, a, x, y, 0, "hall"); err != nil {
			t.Fatalf("hall level %d: %v", want, err)
		}
		e.clk.Advance(time.Hour)
		e.processAll()
		if _, l := e.estateCell(x, y, 0); l != want {
			t.Fatalf("hall level %d, want %d", l, want)
		}
	}
	if _, err := buildEstate(e, a, x, y, 0, "hall"); code(err) != "max_level" {
		t.Fatalf("above the cap of the mine: %v", err)
	}
}

// An order that would end after the estate does is refused: it could never be applied.
func TestEstateOrderMustEndBeforeTheEstate(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb4")
	x, y := heldEstate(t, e, a, "pit")
	e.exec(`UPDATE estates SET expires_at=$3 WHERE world_id=$1 AND x=$2 AND y=$4`, e.world, x, e.clk.Now().Add(5*time.Second), y)
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); code(err) != "estate_ends_too_soon" {
		t.Fatalf("an order that outlives the estate: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM jobs WHERE estate_cell IS NOT NULL`); n != 0 {
		t.Fatalf("%d jobs were queued", n)
	}
}

// Regression: an estate job must not look like a city job (target level, new building, cell checks).
func TestEstateJobDoesNotChangeTheCityBuildSteps(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb5")
	x, y := heldEstate(t, e, a, "pit")
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	cityLevel := e.view(a).City.Buildings["lumber"]
	for _, b := range e.view(a).Buildings {
		if b.ID == "lumber" && b.TargetLevel != cityLevel {
			t.Fatalf("city target level %d, want %d", b.TargetLevel, cityLevel)
		}
	}
	job, err := buildAt(e, a, "lumber", nil)
	if err != nil {
		t.Fatal(err)
	}
	if job.Level != cityLevel+1 || job.EstateCell != nil {
		t.Fatalf("the city lumber must go to level %d: %+v", cityLevel+1, job)
	}
}

// A cancel gives the standard refund and frees the cell.
func TestCancelOfAnEstateOrder(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb6")
	x, y := heldEstate(t, e, a, "pit")
	job, err := buildEstate(e, a, x, y, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.CancelJob(ci, job.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := buildEstate(e, a, x, y, 0, "lumber"); err != nil {
		t.Fatalf("the cell is free after the cancel: %v", err)
	}
}

// Race: several orders on one cell queue exactly one job.
func TestConcurrentEstateOrders(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("eb7")
	x, y := heldEstate(t, e, a, "pit")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, b := range []string{"lumber", "farm", "lumber", "farm"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := buildEstate(e, a, x, y, 2, b)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				ok++
			case "cell_occupied":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d orders queued on one cell, want 1", ok)
	}
}

func TestPackWithoutEstatesRefusesEstateOrders(t *testing.T) {
	e := newEnv(t)
	a := e.player("eb8")
	if _, err := buildEstate(e, a, 1, 1, 0, "lumber"); code(err) != "not_an_estate" {
		t.Fatalf("a pack without estates: %v", err)
	}
}
