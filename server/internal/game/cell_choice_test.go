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

// newCellChoiceEnv adds the buildings smithy and chapel (plain) and mill (needs a food deposit) as clones of barracks.
// The layout has 8 cells: 2 dead and 1 food deposit; lumber and farm take two plain cells at the first use.
func newCellChoiceEnv(t *testing.T) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var barracks map[string]any
	blds := m["buildings"].([]any)
	for _, b := range blds {
		if b.(map[string]any)["id"] == "barracks" {
			barracks = b.(map[string]any)
		}
	}
	for _, id := range []string{"smithy", "chapel", "mill"} {
		c := map[string]any{}
		for k, v := range barracks {
			c[k] = v
		}
		c["id"] = id
		blds = append(blds, c)
	}
	m["buildings"] = blds
	l := pack.CityLayout{StartCells: 8, CapitalCells: 8, MaxByLevel: []int{8}, ExtraCities: 1, LevelBuilding: "hall",
		CellKinds: map[string]int{"dead": 2, "food": 1}, CapitalCellKinds: map[string]int{"dead": 2, "food": 1},
		DepositBuildings: map[string]string{"mill": "food"}}
	m["params"].(map[string]any)["cityLayout"] = l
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

func (e *env) readyPlayer(name string) player {
	e.t.Helper()
	a := e.player(name)
	e.give(a, pack.Amounts{"wood": 100000, "gold": 100000, "food": 100000})
	e.setBuildings(a, map[string]int{"hall": 2})
	e.touch(a)
	return a
}

func buildAt(e *env, p player, building string, cell *int) (*game.Job, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.BuildAt(ci, building, cell) })
	if err != nil {
		return nil, err
	}
	return out.(*game.Job), nil
}

func intp(n int) *int { return &n }

// firstCell returns the lowest cell index for which pred holds.
func firstCell(t *testing.T, rows []cellRow, pred func(cellRow) bool) int {
	t.Helper()
	for _, r := range rows {
		if pred(r) {
			return r.idx
		}
	}
	t.Fatal("no such cell")
	return -1
}

var (
	isFreePlain = func(r cellRow) bool { return !r.dead && r.hasDepositKind == "" && r.building == "" }
	isDead      = func(r cellRow) bool { return r.dead }
	isFood      = func(r cellRow) bool { return r.hasDepositKind == "food" && r.building == "" }
	isLumber    = func(r cellRow) bool { return r.building == "lumber" }
)

// The player picks the cell; the building stands there when it is done.
func TestBuildOnAChosenCell(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc1")
	rows := e.cellRows(a.city)
	var plain []int
	for _, r := range rows {
		if isFreePlain(r) {
			plain = append(plain, r.idx)
		}
	}
	if len(plain) < 2 {
		t.Fatalf("setup: %d free plain cells", len(plain))
	}
	want := plain[len(plain)-1] // not the lowest one, so a default pick would differ
	job, err := buildAt(e, a, "smithy", intp(want))
	if err != nil {
		t.Fatal(err)
	}
	if job.CellIndex == nil || *job.CellIndex != want {
		t.Fatalf("job cell %v, want %d", job.CellIndex, want)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	got := e.cellRows(a.city)
	if got[want].building != "smithy" {
		t.Fatalf("cell %d holds %q, want smithy: %+v", want, got[want].building, got)
	}
	e.assertCityMirror(a.city, 8)
}

func TestChosenCellRefusals(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc2")
	rows := e.cellRows(a.city)
	dead, food, lumber := firstCell(t, rows, isDead), firstCell(t, rows, isFood), firstCell(t, rows, isLumber)
	plain := firstCell(t, rows, isFreePlain)
	for name, tc := range map[string]struct {
		building string
		cell     int
		want     string
	}{
		"dead cell":              {"smithy", dead, "cell_unavailable"},
		"deposit cell for plain": {"smithy", food, "cell_unavailable"},
		"plain cell for deposit": {"mill", plain, "cell_unavailable"},
		"occupied":               {"smithy", lumber, "cell_occupied"},
		"below the plan":         {"smithy", -1, "cell_out_of_range"},
		"above the plan":         {"smithy", 99, "cell_out_of_range"},
	} {
		if _, err := buildAt(e, a, tc.building, intp(tc.cell)); code(err) != tc.want {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	if e.count(`SELECT count(*) FROM jobs WHERE city_id=$1 AND kind='build' AND status='queued'`, a.city) != 0 {
		t.Fatal("a refused order must queue nothing")
	}
}

func TestDepositBuildingOnTheChosenDepositCell(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc3")
	food := firstCell(t, e.cellRows(a.city), isFood)
	if _, err := buildAt(e, a, "mill", intp(food)); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if got := e.cellRows(a.city)[food].building; got != "mill" {
		t.Fatalf("the mill stands on %q", got)
	}
}

// A cell under construction is reserved: nobody else can order a building on it until the job ends or is cancelled.
func TestCellUnderConstructionIsReserved(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc4")
	plain := firstCell(t, e.cellRows(a.city), isFreePlain)
	job, err := buildAt(e, a, "smithy", intp(plain))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildAt(e, a, "chapel", intp(plain)); code(err) != "cell_occupied" {
		t.Fatalf("a reserved cell: %v", err)
	}
	if got := e.view(a).Plan[plain].Reserved; got != "smithy" {
		t.Fatalf("the plan shows %q under construction, want smithy", got)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.CancelJob(ci, job.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := buildAt(e, a, "chapel", intp(plain)); err != nil {
		t.Fatalf("the cell is free again after the cancel: %v", err)
	}
}

// Without a chosen cell the engine picks the lowest fitting one and reserves it, so two orders never clash.
func TestAutoChoiceReservesACell(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc5")
	rows := e.cellRows(a.city)
	lowest := firstCell(t, rows, isFreePlain)
	first, err := buildAt(e, a, "smithy", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildAt(e, a, "chapel", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.CellIndex == nil || *first.CellIndex != lowest {
		t.Fatalf("the first order got cell %v, want the lowest plain cell %d", first.CellIndex, lowest)
	}
	if second.CellIndex == nil || *second.CellIndex == *first.CellIndex {
		t.Fatalf("the second order got cell %v, the first has %d", second.CellIndex, *first.CellIndex)
	}
}

func TestUpgradeAndCitadelTakeNoChosenCell(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc6")
	if _, err := buildAt(e, a, "lumber", intp(0)); code(err) != "cell_not_needed" {
		t.Fatalf("upgrade with a cell: %v", err)
	}
	if _, err := buildAt(e, a, "hall", intp(0)); code(err) != "cell_not_needed" {
		t.Fatalf("citadel with a cell: %v", err)
	}
	if _, err := buildAt(e, a, "lumber", nil); err != nil {
		t.Fatalf("an upgrade needs no cell: %v", err)
	}
}

// Race: two orders on one cell queue exactly one building.
func TestConcurrentBuildsOnTheSameCell(t *testing.T) {
	e := newCellChoiceEnv(t)
	a := e.readyPlayer("cc7")
	plain := firstCell(t, e.cellRows(a.city), isFreePlain)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, b := range []string{"smithy", "chapel"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := buildAt(e, a, b, intp(plain))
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
	if n := e.count(`SELECT count(*) FROM jobs WHERE city_id=$1 AND kind='build' AND status='queued' AND cell_index=$2`, a.city, plain); n != 1 {
		t.Fatalf("%d queued jobs hold the cell, want 1", n)
	}
}

// A pack without cell rules cannot choose a cell.
func TestChoosingACellNeedsCellRules(t *testing.T) {
	e := newEnv(t)
	a := e.player("cc8")
	e.setBuildings(a, map[string]int{"hall": 2})
	e.give(a, pack.Amounts{"wood": 10000})
	if _, err := buildAt(e, a, "barracks", intp(3)); code(err) != "cell_choice_unavailable" {
		t.Fatalf("a pack without cell rules: %v", err)
	}
}
