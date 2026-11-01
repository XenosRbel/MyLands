package game_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

// kindLayout: lumber needs a wood deposit and barracks a food deposit; hall is the citadel.
func kindLayout(cells int, kinds map[string]int) pack.CityLayout {
	return pack.CityLayout{
		StartCells: cells, CapitalCells: cells, MaxByLevel: []int{cells}, ExtraCities: 1, LevelBuilding: "hall",
		CellKinds: kinds, CapitalCellKinds: kinds,
		DepositBuildings: map[string]string{"lumber": "wood", "barracks": "food"},
	}
}

type cellRow struct {
	idx            int
	deposit, dead  bool
	building       string
	hasDepositKind string
}

func (e *env) cellRows(city int64) []cellRow {
	e.t.Helper()
	rows, err := e.s.DB.Query(ctx, `SELECT k.cell_index, coalesce(k.deposit,''), k.obstacle_kind IS NOT NULL, coalesce(b.building_id,'')
		FROM city_cells k LEFT JOIN city_buildings b ON b.cell_id=k.id WHERE k.city_id=$1 ORDER BY k.cell_index`, city)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []cellRow
	for rows.Next() {
		var r cellRow
		if err := rows.Scan(&r.idx, &r.hasDepositKind, &r.dead, &r.building); err != nil {
			e.t.Fatal(err)
		}
		r.deposit = r.hasDepositKind != ""
		out = append(out, r)
	}
	return out
}

func countCells(rows []cellRow, pred func(cellRow) bool) int {
	n := 0
	for _, r := range rows {
		if pred(r) {
			n++
		}
	}
	return n
}

// ML-M01 (P-058, P-060): the first use rolls deposit and dead cells; a deposit building keeps its cell and its quota.
func TestCellsRolledOnFirstUsePinsDepositBuildings(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(6, map[string]int{"wood": 1, "dead": 2}))
	a := e.player("roll")
	e.touch(a)
	if e.count(`SELECT count(*) FROM cities WHERE id=$1 AND cells_rolled`, a.city) != 1 {
		t.Fatal("cells_rolled must be set")
	}
	rows := e.cellRows(a.city)
	if len(rows) != 6 {
		t.Fatalf("%d cells, want 6", len(rows))
	}
	if n := countCells(rows, func(r cellRow) bool { return r.dead }); n != 2 {
		t.Fatalf("%d dead cells, want 2", n)
	}
	if n := countCells(rows, func(r cellRow) bool { return r.hasDepositKind == "wood" }); n != 1 {
		t.Fatalf("%d wood deposits, want 1 (the quota is used by the lumber cell)", n)
	}
	if n := countCells(rows, func(r cellRow) bool { return r.hasDepositKind == "wood" && r.building == "lumber" }); n != 1 {
		t.Fatal("the lumber building must stand on the wood deposit")
	}
	if n := countCells(rows, func(r cellRow) bool { return r.dead && r.building != "" }); n != 0 {
		t.Fatalf("%d buildings on dead cells", n)
	}
	e.assertCityMirror(a.city, 6)
}

// P-061: a deposit building goes only on a free cell with its deposit.
func TestDepositBuildingStandsOnItsDeposit(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(6, map[string]int{"food": 1, "dead": 1}))
	a := e.player("dep")
	e.give(a, pack.Amounts{"wood": 100000, "gold": 100000, "food": 100000})
	e.setBuildings(a, map[string]int{"hall": 2}) // barracks needs the hall at level 2
	e.touch(a)
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "barracks") })
	e.clk.Advance(time.Hour)
	e.processAll()
	rows := e.cellRows(a.city)
	if n := countCells(rows, func(r cellRow) bool { return r.hasDepositKind == "food" && r.building == "barracks" }); n != 1 {
		t.Fatalf("barracks must stand on the food deposit: %+v", rows)
	}
}

func TestDepositBuildingWithoutItsDepositIsRefused(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(6, map[string]int{"dead": 1})) // no food deposit at all
	a := e.player("nodep")
	e.give(a, pack.Amounts{"wood": 100000, "gold": 100000, "food": 100000})
	e.setBuildings(a, map[string]int{"hall": 2}) // barracks needs the hall at level 2
	e.touch(a)
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "barracks") }); code(err) != "no_deposit_cell" {
		t.Fatalf("barracks without a food deposit: %v", err)
	}
}

// Plain buildings never take deposit or dead cells.
func TestPlainBuildingsAvoidDepositAndDeadCells(t *testing.T) {
	// 4 cells: lumber and farm stand there, one more cell is dead, so one plain cell is left.
	e := newLayoutEnv(t, pack.CityLayout{StartCells: 4, CapitalCells: 4, MaxByLevel: []int{4}, ExtraCities: 1, LevelBuilding: "hall",
		CellKinds: map[string]int{"wood": 1, "dead": 1}, CapitalCellKinds: map[string]int{"wood": 1, "dead": 1},
		DepositBuildings: map[string]string{"lumber": "wood"}})
	a := e.player("plain")
	e.give(a, pack.Amounts{"wood": 100000, "gold": 100000, "food": 100000})
	e.setBuildings(a, map[string]int{"hall": 2}) // barracks needs the hall at level 2
	e.touch(a)
	e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "barracks") })
	e.clk.Advance(time.Hour)
	e.processAll()
	rows := e.cellRows(a.city)
	if n := countCells(rows, func(r cellRow) bool { return r.building == "barracks" && !r.dead && r.hasDepositKind == "" }); n != 1 {
		t.Fatalf("barracks must stand on the plain cell: %+v", rows)
	}
	e.assertCityMirror(a.city, 4)
}

func TestNoPlainCellLeftRefusesPlainBuilding(t *testing.T) {
	e := newLayoutEnv(t, pack.CityLayout{StartCells: 3, CapitalCells: 3, MaxByLevel: []int{3}, ExtraCities: 1, LevelBuilding: "hall",
		CellKinds: map[string]int{"wood": 1, "dead": 1}, CapitalCellKinds: map[string]int{"wood": 1, "dead": 1},
		DepositBuildings: map[string]string{"lumber": "wood"}})
	a := e.player("full")
	e.give(a, pack.Amounts{"wood": 100000, "gold": 100000, "food": 100000})
	e.setBuildings(a, map[string]int{"hall": 2}) // barracks needs the hall at level 2
	e.touch(a)                                   // lumber on the wood cell, farm on a plain cell, the last cell is dead
	if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "barracks") }); code(err) != "no_free_cell" {
		t.Fatalf("no plain cell is free: %v", err)
	}
}

// P-060: a city rolled before the rule keeps its buildings and gets the same layout again (deterministic).
func TestRollIsDeterministicForLegacyCities(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(8, map[string]int{"wood": 1, "dead": 2}))
	a := e.player("legacy")
	e.touch(a)
	first := e.cellRows(a.city)
	e.exec(`UPDATE city_cells SET deposit=NULL, obstacle_kind=NULL WHERE city_id=$1`, a.city)
	e.exec(`UPDATE cities SET cells_rolled=false WHERE id=$1`, a.city)
	e.touch(a)
	second := e.cellRows(a.city)
	if len(first) != len(second) {
		t.Fatalf("%d vs %d cells", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("cell %d differs: %+v vs %+v", i, first[i], second[i])
		}
	}
}

// Race: several commands on a fresh city roll its cells exactly once.
func TestConcurrentFirstUseRollsOnce(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(8, map[string]int{"wood": 1, "dead": 2}))
	a := e.player("race")
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil }); err != nil {
				t.Errorf("command: %v", err)
			}
		}()
	}
	wg.Wait()
	rows := e.cellRows(a.city)
	if n := countCells(rows, func(r cellRow) bool { return r.dead }); n != 2 {
		t.Fatalf("%d dead cells, want 2", n)
	}
	if n := countCells(rows, func(r cellRow) bool { return r.hasDepositKind == "wood" }); n != 1 {
		t.Fatalf("%d wood deposits, want 1", n)
	}
}

// A pack without quotas keeps the old behaviour and rolls nothing.
func TestNoQuotasMeansNoRoll(t *testing.T) {
	e := newLayoutEnv(t, pack.CityLayout{StartCells: 5, CapitalCells: 5, MaxByLevel: []int{5}, ExtraCities: 1, LevelBuilding: "hall"})
	a := e.player("noq")
	e.touch(a)
	if e.count(`SELECT count(*) FROM city_cells WHERE city_id=$1 AND (deposit IS NOT NULL OR obstacle_kind IS NOT NULL)`, a.city) != 0 {
		t.Fatal("no quotas must leave every cell plain")
	}
}

// The city view lists every cell with its kind, deposit and building, so a client can draw the plan.
func TestCityViewShowsTheCellPlan(t *testing.T) {
	e := newLayoutEnv(t, kindLayout(6, map[string]int{"wood": 1, "dead": 2}))
	a := e.player("plan")
	v := e.view(a)
	if len(v.Plan) != 6 || v.Cells != 6 {
		t.Fatalf("plan has %d cells, view says %d, want 6", len(v.Plan), v.Cells)
	}
	rows := e.cellRows(a.city)
	for i, c := range v.Plan {
		if c.Index != i {
			t.Fatalf("cell %d has index %d", i, c.Index)
		}
		switch {
		case rows[i].dead && c.Kind != "dead":
			t.Fatalf("cell %d is dead in the database but %q in the view", i, c.Kind)
		case rows[i].hasDepositKind != "" && (c.Kind != "deposit" || c.Deposit != rows[i].hasDepositKind):
			t.Fatalf("cell %d deposit %q kind %q, database %q", i, c.Deposit, c.Kind, rows[i].hasDepositKind)
		case !rows[i].dead && rows[i].hasDepositKind == "" && c.Kind != "plain":
			t.Fatalf("cell %d is plain in the database but %q in the view", i, c.Kind)
		}
		if c.Building != rows[i].building {
			t.Fatalf("cell %d building %q, database %q", i, c.Building, rows[i].building)
		}
	}
	if countCells(rows, func(r cellRow) bool { return r.building == "lumber" }) != 1 {
		t.Fatal("setup: lumber must stand on a cell")
	}
}

func TestCityViewShowsBiomeAndServerCompatibleBuildings(t *testing.T) {
	l := kindLayout(8, map[string]int{"wood": 2, "dead": 1})
	l.DepositFreeTech = "axes"
	e := newLayoutEnvWithStart(t, l, map[string]int{"hall": 1})
	a := e.player("cellart")
	e.exec(`UPDATE players SET techs = jsonb_set(techs, '{axes}', '1') WHERE id=$1`, a.pid)
	e.touch(a)

	var wantTerrain string
	if err := e.s.DB.QueryRow(ctx, `SELECT terrain FROM tiles WHERE world_id=(SELECT world_id FROM cities WHERE id=$1)
		AND x=(SELECT x FROM cities WHERE id=$1) AND y=(SELECT y FROM cities WHERE id=$1)`, a.city).Scan(&wantTerrain); err != nil {
		t.Fatal(err)
	}
	v := e.view(a)
	if v.Terrain != wantTerrain {
		t.Fatalf("view terrain %q, want map terrain %q", v.Terrain, wantTerrain)
	}
	var depositCell, plainCell *game.CellView
	for i := range v.Plan {
		c := &v.Plan[i]
		if c.Building != "" || c.Reserved != "" {
			continue
		}
		if c.Kind == "deposit" && c.Deposit == "wood" {
			depositCell = c
		}
		if c.Kind == "plain" {
			plainCell = c
		}
	}
	if depositCell == nil || plainCell == nil {
		t.Fatalf("setup needs an empty wood deposit and a plain cell: %+v", v.Plan)
	}
	if !slices.Contains(depositCell.EligibleBuildings, "lumber") || !slices.Contains(depositCell.EligibleBuildings, "farm") {
		t.Fatalf("deposit compatibility did not include lumber and depositFreeTech farm: %+v", depositCell.EligibleBuildings)
	}
	if !slices.Contains(plainCell.EligibleBuildings, "farm") || slices.Contains(plainCell.EligibleBuildings, "lumber") {
		t.Fatalf("plain compatibility is incorrect: %+v", plainCell.EligibleBuildings)
	}
}
