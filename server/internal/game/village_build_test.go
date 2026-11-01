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

// newVillageEnv: villages have three cells (a wood deposit and two plain ones); lumber needs the deposit, barracks a plain cell.
// The capital hall may reach level 5 (levelLayout). requiresTech may be empty.
func newVillageEnv(t *testing.T, requiresTech string) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if requiresTech != "" {
		techs := m["techs"].([]any)
		found := false
		for _, rawTech := range techs {
			if rawTech.(map[string]any)["id"] == requiresTech {
				found = true
				break
			}
		}
		if !found {
			base := techs[0].(map[string]any)
			tech := make(map[string]any, len(base))
			for key, value := range base {
				tech[key] = value
			}
			tech["id"] = requiresTech
			tech["name"] = map[string]any{"en": "Village Science"}
			techs = append(techs, tech)
			m["techs"] = techs
		}
	}
	l := levelLayout()
	l.DepositBuildings = map[string]string{"lumber": "wood"}
	l.CellKinds, l.CapitalCellKinds = map[string]int{"dead": 1}, map[string]int{"dead": 1} // cells are chosen, as in mylands
	prm := m["params"].(map[string]any)
	prm["cityLayout"] = l
	prm["villages"] = pack.VillageParams{Count: 4, Cells: []string{"wood", "", ""}, Buildings: []string{"lumber", "barracks", "farm"},
		RequiresTech: requiresTech, YieldBonusPct: 30, DecaySeconds: 691200, RepairPct: 50}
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

// villagePlayer has the hall at level 5, the gate open and plenty of resources.
func (e *env) villagePlayer(name string) player {
	e.t.Helper()
	a := e.player(name)
	e.give(a, pack.Amounts{"wood": 100000, "food": 100000, "gold": 100000})
	e.setBuildings(a, map[string]int{"hall": 5})
	e.exec(`UPDATE cities SET gate_state='open', gate_changes_at=NULL WHERE id=$1`, a.city)
	e.touch(a)
	return a
}

func buildVillage(e *env, p player, village, cell int, building string) (*game.Job, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.BuildVillage(ci, village, cell, building) })
	if err != nil {
		return nil, err
	}
	return out.(*game.Job), nil
}

func (e *env) villageRows(city int64) map[[2]int][2]any {
	e.t.Helper()
	rows, err := e.s.DB.Query(ctx, `SELECT village, cell, building_id, level FROM village_buildings WHERE city_id=$1`, city)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[[2]int][2]any{}
	for rows.Next() {
		var v, c, l int
		var b string
		if err := rows.Scan(&v, &c, &b, &l); err != nil {
			e.t.Fatal(err)
		}
		out[[2]int{v, c}] = [2]any{b, l}
	}
	return out
}

// ML-M02 slice 14: a building is ordered on a village cell, paid at once and stands there when the job ends.
func TestBuildInAVillage(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb1")
	before := e.view(a).Resources["wood"]
	job, err := buildVillage(e, a, 2, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	if job.Village == nil || *job.Village != 2 || job.VillageCell == nil || *job.VillageCell != 0 || job.Level != 1 || job.Repair {
		t.Fatalf("job %+v", job)
	}
	if after := e.view(a).Resources["wood"]; after >= before {
		t.Fatalf("wood %d -> %d: the order must be paid", before, after)
	}
	v := e.view(a)
	if c := v.Villages[2].Cells[0]; c.Reserved != "lumber" || c.Building != "" {
		t.Fatalf("cell under construction %+v", c)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if got := e.villageRows(a.city)[[2]int{2, 0}]; got != [2]any{"lumber", 1} {
		t.Fatalf("village rows %v", e.villageRows(a.city))
	}
	v = e.view(a)
	if c := v.Villages[2].Cells[0]; c.Building != "lumber" || c.Level != 1 || c.Durability != 100 || c.Reserved != "" || c.Deposit != "wood" {
		t.Fatalf("built cell %+v", c)
	}
	if v.City.Buildings["lumber"] != 1 { // the one of the start; the village lumber is not a city building
		t.Fatalf("a village building is not a city building: %v", v.City.Buildings)
	}
	e.assertCityMirror(a.city, 51)
	// The next order on the same cell upgrades the building.
	if _, err := buildVillage(e, a, 2, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if got := e.villageRows(a.city)[[2]int{2, 0}]; got != [2]any{"lumber", 2} {
		t.Fatalf("upgrade %v", got)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

func TestVillageViewQuotesFromCellLevelNotCityBuildingLevel(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vquote")
	v := e.view(a)
	var cityLumber *game.BuildingView
	for i := range v.Buildings {
		if v.Buildings[i].ID == "lumber" {
			cityLumber = &v.Buildings[i]
		}
	}
	if cityLumber == nil || cityLumber.Next == nil || cityLumber.Next.Level != 2 {
		t.Fatalf("setup needs city lumber level 1, got %+v", cityLumber)
	}
	var lumber *game.VillageBuildOption
	for i := range v.Villages[0].Cells[0].Options {
		if v.Villages[0].Cells[0].Options[i].ID == "lumber" {
			lumber = &v.Villages[0].Cells[0].Options[i]
		}
	}
	if lumber == nil || lumber.Next == nil || lumber.Next.Level != 1 {
		t.Fatalf("village lumber quote must begin at cell level 0, got %+v", lumber)
	}
	if lumber.Next.Cost == nil {
		t.Fatal("village option has no cell-specific cost")
	}

	if _, err := buildVillage(e, a, 0, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	v = e.view(a)
	var upgrade *game.VillageBuildOption
	for i := range v.Villages[0].Cells[0].Options {
		if v.Villages[0].Cells[0].Options[i].ID == "lumber" {
			upgrade = &v.Villages[0].Cells[0].Options[i]
		}
	}
	if upgrade == nil || upgrade.Next == nil || upgrade.Next.Level != 2 {
		t.Fatalf("village upgrade quote must use village cell level 1, got %+v", upgrade)
	}
}

func TestVillageViewExplainsGlobalBuildBlocks(t *testing.T) {
	e := newVillageEnv(t, "village_science")
	a := e.player("vblocked")
	e.setBuildings(a, map[string]int{"hall": 4}) // below the city level cap
	e.touch(a)
	v := e.view(a)
	for _, opt := range v.Villages[0].Cells[1].Options {
		if opt.Blocked != "village_tech_required" {
			t.Fatalf("option %s blocked %q, want village_tech_required", opt.ID, opt.Blocked)
		}
	}
}

func TestVillageBuildRefusals(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb2")
	if _, err := buildVillage(e, a, 0, 1, "barracks"); err != nil { // fills village 0 cell 1
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		village, cell int
		building      string
		want          string
	}{
		"village below":       {-1, 0, "lumber", "village_out_of_range"},
		"village above":       {4, 0, "lumber", "village_out_of_range"},
		"cell below":          {0, -1, "lumber", "village_out_of_range"},
		"cell above":          {0, 3, "lumber", "village_out_of_range"},
		"unknown building":    {0, 0, "nope", "invalid_request"},
		"building not listed": {0, 0, "hall", "building_not_for_village"},
		"deposit on plain":    {0, 2, "lumber", "cell_unavailable"},
		"plain on deposit":    {0, 0, "farm", "cell_unavailable"},
		"other building":      {0, 1, "farm", "cell_occupied"},
	} {
		if _, err := buildVillage(e, a, tc.village, tc.cell, tc.building); code(err) != tc.want {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	if n := e.count(`SELECT count(*) FROM jobs WHERE city_id=$1 AND village IS NOT NULL AND status='queued'`, a.city); n != 1 {
		t.Fatalf("%d village jobs, only the first order is valid", n)
	}
}

// P-030: the hall is at the limit of the city and the gate is open.
func TestVillageBuildNeedsHallAtLimitAndOpenGate(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb3")
	e.setBuildings(a, map[string]int{"hall": 4})
	if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "village_hall_level" {
		t.Fatalf("hall below the limit: %v", err)
	}
	e.setBuildings(a, map[string]int{"hall": 5})
	for _, st := range []string{"closed", "closing", "opening"} {
		e.exec(`UPDATE cities SET gate_state=$2, gate_changes_at=CASE WHEN $2 IN ('opening','closing') THEN now() + interval '1 hour' END WHERE id=$1`, a.city, st)
		if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "gate_not_open" {
			t.Fatalf("gate %s: %v", st, err)
		}
	}
}

// P-066: the science is a stub; a pack may name one and then it is checked.
func TestVillageBuildChecksTheScienceWhenThePackNamesOne(t *testing.T) {
	e := newVillageEnv(t, "axes")
	a := e.villagePlayer("vb4")
	if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "village_tech_required" {
		t.Fatalf("without the science: %v", err)
	}
	e.exec(`UPDATE players SET techs = jsonb_set(techs, '{axes}', '1') WHERE id=$1`, a.pid)
	if _, err := buildVillage(e, a, 0, 0, "lumber"); err != nil {
		t.Fatalf("with the science: %v", err)
	}
}

// A queued order reserves its village cell; a cancel frees it and refunds like any job.
func TestVillageCellReservedUntilCancel(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb5")
	job, err := buildVillage(e, a, 1, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildVillage(e, a, 1, 0, "lumber"); code(err) != "cell_occupied" {
		t.Fatalf("second order on a reserved cell: %v", err)
	}
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.CancelJob(ci, job.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := buildVillage(e, a, 1, 0, "lumber"); err != nil {
		t.Fatalf("the cell is free after the cancel: %v", err)
	}
}

// Regression: a village job must not look like a city job (level, new-building and cell checks).
func TestVillageJobDoesNotChangeTheCityBuildSteps(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb6")
	if _, err := buildVillage(e, a, 0, 1, "barracks"); err != nil {
		t.Fatal(err)
	}
	job, err := buildAt(e, a, "barracks", nil)
	if err != nil {
		t.Fatal(err)
	}
	if job.Level != 1 || job.Village != nil || job.CellIndex == nil {
		t.Fatalf("the city barracks must start at level 1 on a city cell: %+v", job)
	}
	for _, b := range e.view(a).Buildings {
		if b.ID == "barracks" && b.TargetLevel != 1 {
			t.Fatalf("city target level %d, want 1", b.TargetLevel)
		}
	}
}

// Race: two orders on one village cell queue exactly one building.
func TestConcurrentVillageOrders(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb7")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, b := range []string{"barracks", "farm"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := buildVillage(e, a, 3, 1, b)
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

func TestPackWithoutVillagesRefusesVillageOrders(t *testing.T) {
	e := newEnv(t)
	a := e.player("vb8")
	if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "villages_unavailable" {
		t.Fatalf("a pack without villages: %v", err)
	}
	if v := e.view(a); len(v.Villages) != 0 {
		t.Fatalf("view lists %d villages", len(v.Villages))
	}
}

// Deleting a city removes the buildings of its villages.
func TestDeleteCityRemovesVillageBuildings(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vb9")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 100000})
	e.setBuildings(second, map[string]int{"hall": 3})
	e.exec(`UPDATE cities SET gate_state='open', gate_changes_at=NULL WHERE id=$1`, second.city)
	if _, err := buildVillage(e, second, 0, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if len(e.villageRows(second.city)) != 1 {
		t.Fatalf("setup: %v", e.villageRows(second.city))
	}
	if _, err := deleteCity(e, second, true); err != nil {
		t.Fatal(err)
	}
	if n := len(e.villageRows(second.city)); n != 0 {
		t.Fatalf("%d village rows stay after the city is deleted", n)
	}
}

// P-033: closing the gate cancels the orders of the villages at once with the standard refund; city orders stay.
func TestClosingTheGateCancelsVillageOrders(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vg1")
	e.give(a, pack.Amounts{"wood": 500}) // wood is capped: a refund above the cap is lost
	cityJob, err := buildAt(e, a, "barracks", nil)
	if err != nil {
		t.Fatal(err)
	}
	vJob, err := buildVillage(e, a, 0, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	before := e.view(a).Resources["wood"]
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) })
	want := vJob.Cost["wood"] * 80 / 100                                           // cancelRefundPct default
	if got := e.view(a).Resources["wood"] - before; got < want-1 || got > want+5 { // a few units of income while the clock stands still
		t.Fatalf("refund %d, want about %d", got, want)
	}
	var vs, cs string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, vJob.ID).Scan(&vs)
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, cityJob.ID).Scan(&cs)
	if vs != "cancelled" || cs != "queued" {
		t.Fatalf("village job %s, city job %s", vs, cs)
	}
	if n := e.count(`SELECT count(*) FROM game_events WHERE kind='job' AND ref_id=$1 AND status='pending'`, vJob.ID); n != 0 {
		t.Fatalf("%d pending events of the cancelled job", n)
	}
	if c := e.view(a).Villages[0].Cells[0]; c.Reserved != "" {
		t.Fatalf("the cell stays reserved: %+v", c)
	}
	e.clk.Advance(24 * time.Hour)
	e.processAll()
	if len(e.villageRows(a.city)) != 0 {
		t.Fatalf("a cancelled order built something: %v", e.villageRows(a.city))
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// Closing a gate without village orders still works, and orders of other cities are untouched.
func TestClosingTheGateLeavesOtherCitiesAlone(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vg2")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 100000})
	e.setBuildings(second, map[string]int{"hall": 3})
	e.exec(`UPDATE cities SET gate_state='open', gate_changes_at=NULL WHERE id=$1`, second.city)
	job, err := buildVillage(e, second, 1, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) })
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&st)
	if st != "queued" {
		t.Fatalf("the order of the other city is %s", st)
	}
}

// builtVillageLumber builds a village lumber on the wood deposit and returns the wood rate it adds (per hour).
func builtVillageLumber(t *testing.T, e *env, a player) (without, with float64) {
	t.Helper()
	without = e.view(a).Rates.Gross["wood"]
	if _, err := buildVillage(e, a, 0, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	return without, e.view(a).Rates.Gross["wood"]
}

// P-032, P-076: a village building adds its output with the +30 percent bonus and takes no workers.
func TestVillageBuildingProducesWithTheBonus(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vp1")
	workers := e.view(a).Rates.WorkersNeeded
	without, with := builtVillageLumber(t, e, a)
	// lumber: 100 wood per level and hour; the race adds 10 percent to wood production (minimal pack).
	if got, want := with-without, 100*1.3*1.1; got < want-0.01 || got > want+0.01 {
		t.Fatalf("the village adds %.2f wood per hour, want %.2f", got, want)
	}
	if w := e.view(a).Rates.WorkersNeeded; w != workers {
		t.Fatalf("workers needed %d -> %d: a village building takes no workers", workers, w)
	}
}

// P-076: production runs with the gate open or closing, not while it is closed or opening.
func TestVillageProductionFollowsTheGate(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vp2")
	without, with := builtVillageLumber(t, e, a)
	for st, want := range map[string]float64{"open": with, "closing": with, "closed": without, "opening": without} {
		e.exec(`UPDATE cities SET gate_state=$2, gate_changes_at=CASE WHEN $2 IN ('opening','closing') THEN now() + interval '1 hour' END WHERE id=$1`, a.city, st)
		if got := e.view(a).Rates.Gross["wood"]; got < want-0.01 || got > want+0.01 {
			t.Errorf("gate %s: %.2f wood per hour, want %.2f", st, got, want)
		}
	}
}

// The gate closes in the middle of a long wait: the village earns only until the gate is shut.
func TestVillageEarnsOnlyWhileTheGateWorks(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vp3")
	without, with := builtVillageLumber(t, e, a)
	e.give(a, pack.Amounts{"wood": 0})
	e.touch(a)
	start := e.view(a).Resources["wood"]
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.SetGate(ci, false) }) // human: 120 s closing
	e.clk.Advance(time.Hour)
	e.processAll()
	got := float64(e.view(a).Resources["wood"] - start)
	want := without*3600/3600 + (with-without)*120/3600
	if got < want-2 || got > want+2 {
		t.Fatalf("wood earned %.1f in an hour, want about %.1f (village for 120 s only)", got, want)
	}
}

// The building ends inside one long settle: the economy must count it from the end of the job on.
func TestVillageEarnsFromTheEndOfItsJobInOneSettle(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vp4")
	e.give(a, pack.Amounts{"wood": 200})
	city := e.view(a).Rates.Gross["wood"]
	if _, err := buildVillage(e, a, 0, 0, "lumber"); err != nil {
		t.Fatal(err)
	}
	start := e.view(a).Resources["wood"] // after the payment
	e.clk.Advance(3 * time.Hour)         // no command in between: one settle runs the job event and the rest
	got := float64(e.view(a).Resources["wood"] - start)
	if want := city*3 + 100*1.3*1.1*2.9; got < want-5 {
		t.Fatalf("wood earned %.0f in 3 hours, want at least %.0f: the village was not counted after its job", got, want)
	}
}
