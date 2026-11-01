package game

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// Deposit and dead cells of a city (ML-M01, GAME_RULES R-CITY-9, PROPOSED P-058..P-062).
// A cell is plain, a deposit cell or dead. A deposit building stands only on a free cell with its deposit,
// any other building only on a plain cell. A pack without quotas and deposit buildings keeps the old rules.

type cellInfo struct {
	deposit string
	dead    bool
}

// kindsEnabled tells whether the pack has deposit or dead cells.
func (c *pctx) kindsEnabled() bool {
	l := c.p.Params.CityLayout
	return l != nil && (len(l.CellKinds)+len(l.CapitalCellKinds)+len(l.DepositBuildings) > 0)
}

// depositOf is the deposit a building needs, or "" for a plain building.
func (c *pctx) depositOf(building string) string {
	if l := c.p.Params.CityLayout; l != nil {
		return l.DepositBuildings[building]
	}
	return ""
}

// depositFree tells whether the player may put any building on a deposit cell (source: Land arrangement).
func (c *pctx) depositFree() bool {
	l := c.p.Params.CityLayout
	return l != nil && l.DepositFreeTech != "" && c.pl.Techs[l.DepositFreeTech] > 0
}

// loadPlan reads the kind of every cell row of a city.
func (c *pctx) loadPlan(ci *City) (map[int]cellInfo, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT cell_index, coalesce(deposit,''), obstacle_kind IS NOT NULL FROM city_cells WHERE city_id=$1`, ci.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plan := map[int]cellInfo{}
	for rows.Next() {
		var idx int
		var k cellInfo
		if err := rows.Scan(&idx, &k.deposit, &k.dead); err != nil {
			return nil, err
		}
		plan[idx] = k
	}
	return plan, rows.Err()
}

// cellFits tells whether a building can stand on a cell of the given kind.
func (c *pctx) cellFits(building string, k cellInfo) bool {
	if k.dead {
		return false
	}
	if dep := c.depositOf(building); dep != "" {
		return k.deposit == dep
	}
	return k.deposit == "" || c.depositFree()
}

// checkFreeCellByKind refuses a new building type when no free cell of its class is left.
// used holds the other building types that took a cell, built or queued.
func (c *pctx) checkFreeCellByKind(ci *City, id string, used map[string]bool, cells int) error {
	plan, err := c.loadPlan(ci)
	if err != nil {
		return err
	}
	free := 0
	for i := 0; i < cells; i++ {
		if c.cellFits(id, plan[i]) {
			free++
		}
	}
	for b := range used {
		if c.depositOf(b) == c.depositOf(id) {
			free--
		}
	}
	if free > 0 {
		return nil
	}
	if c.depositOf(id) != "" {
		return rule("no_deposit_cell", "no free cell with a %s deposit", c.depositOf(id))
	}
	return rule("no_free_cell", "no free cell in this city")
}

// pickCell chooses the lowest free cell that fits the building.
func (c *pctx) pickCell(building string, plan map[int]cellInfo, occupied map[int]bool, limit int) (int, error) {
	for i := 0; i < limit; i++ {
		if !occupied[i] && c.cellFits(building, plan[i]) {
			return i, nil
		}
	}
	if c.depositOf(building) != "" {
		return 0, rule("no_deposit_cell", "no free cell with a %s deposit", c.depositOf(building))
	}
	return 0, rule("no_free_cell", "no free cell in this city")
}

// rollCells rolls the deposit and dead cells of a city once (P-058, P-059, P-060). Buildings already standing keep their
// cells: a deposit building pins its cell to its deposit, any other building keeps the cell plain.
func (c *pctx) rollCells(ci *City) error {
	l := c.p.Params.CityLayout
	if !c.kindsEnabled() || ci.CellsRolled {
		return nil
	}
	// place the standing buildings first, so their cells are known
	if err := c.syncCityBuildings(ci); err != nil {
		return err
	}
	cells, err := c.cellCount(ci)
	if err != nil {
		return err
	}
	occupied := map[int]bool{}
	pinned := map[int]string{}
	rows, err := c.tx.Query(c.ctx, `SELECT k.cell_index, b.building_id FROM city_buildings b JOIN city_cells k ON k.id=b.cell_id WHERE b.city_id=$1`, ci.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var idx int
		var building string
		if err := rows.Scan(&idx, &building); err != nil {
			rows.Close()
			return err
		}
		if dep := c.depositOf(building); dep != "" {
			pinned[idx] = dep
		} else {
			occupied[idx] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var seed int64
	if err := c.tx.QueryRow(c.ctx, `SELECT seed FROM worlds WHERE id=$1`, c.pl.WorldID).Scan(&seed); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	quotas := l.CellKinds
	if ci.IsCapital {
		quotas = l.CapitalCellKinds
	}
	for idx, kind := range rules.CellKinds(seed, ci.ID, cells, quotas, occupied, pinned) {
		if kind == "dead" {
			_, err = c.tx.Exec(c.ctx, `UPDATE city_cells SET obstacle_kind='dead', deposit=NULL WHERE city_id=$1 AND cell_index=$2`, ci.ID, idx)
		} else {
			_, err = c.tx.Exec(c.ctx, `UPDATE city_cells SET deposit=$3, obstacle_kind=NULL WHERE city_id=$1 AND cell_index=$2`, ci.ID, idx, kind)
		}
		if err != nil {
			return err
		}
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE cities SET cells_rolled=true WHERE id=$1`, ci.ID); err != nil {
		return err
	}
	ci.CellsRolled = true
	return nil
}

// cellPlanView lists cells 0..cells-1 with their kind and the building that stands on each.
func (c *pctx) cellPlanView(ci *City, cells int) ([]CellView, error) {
	if cells <= 0 {
		return nil, nil
	}
	jobRows, err := c.tx.Query(c.ctx, `SELECT cell_index, item_id FROM jobs WHERE city_id=$1 AND kind='build' AND status='queued' AND cell_index IS NOT NULL`, ci.ID)
	if err != nil {
		return nil, err
	}
	reserved := map[int]string{}
	for jobRows.Next() {
		var idx int
		var item string
		if err := jobRows.Scan(&idx, &item); err != nil {
			jobRows.Close()
			return nil, err
		}
		reserved[idx] = item
	}
	jobRows.Close()
	if err := jobRows.Err(); err != nil {
		return nil, err
	}
	buildJobs, err := c.openJobs(ci.ID, "build")
	if err != nil {
		return nil, err
	}
	rows, err := c.tx.Query(c.ctx, `SELECT k.cell_index, coalesce(k.deposit,''), k.obstacle_kind IS NOT NULL, coalesce(b.building_id,''), k.terraform_until
		FROM city_cells k LEFT JOIN city_buildings b ON b.cell_id=k.id WHERE k.city_id=$1`, ci.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plan := make([]CellView, cells)
	for i := range plan {
		plan[i] = CellView{Index: i, Kind: "plain"}
	}
	for rows.Next() {
		var idx int
		var deposit, building string
		var dead bool
		var until *time.Time
		if err := rows.Scan(&idx, &deposit, &dead, &building, &until); err != nil {
			return nil, err
		}
		if idx >= cells {
			continue
		}
		cv := CellView{Index: idx, Kind: "plain", Building: building, TerraformUntil: until, Reserved: reserved[idx]}
		switch {
		case dead:
			cv.Kind = "dead"
		case deposit != "":
			cv.Kind, cv.Deposit = "deposit", deposit
		}
		plan[idx] = cv
	}
	for idx, item := range reserved { // a reserved cell without a row yet
		if idx < cells && plan[idx].Reserved == "" {
			plan[idx].Reserved = item
		}
	}
	for i := range plan {
		cell := plan[i]
		if cell.Building != "" || cell.Reserved != "" {
			plan[i].EligibleBuildings = []string{}
			continue
		}
		kind := cellInfo{deposit: cell.Deposit, dead: cell.Kind == "dead"}
		for j := range c.p.Buildings {
			b := &c.p.Buildings[j]
			if !pack.Allowed(b.Races, c.pl.Race) || b.ID == c.p.Params.CityLayout.LevelBuilding || ci.Buildings[b.ID] > 0 || hasJobFor(buildJobs, b.ID) {
				continue
			}
			if c.cellFits(b.ID, kind) {
				plan[i].EligibleBuildings = append(plan[i].EligibleBuildings, b.ID)
			}
		}
		if plan[i].EligibleBuildings == nil {
			plan[i].EligibleBuildings = []string{}
		}
	}
	return plan, rows.Err()
}

func hintKey(cityID int64, building string) string { return fmt.Sprintf("%d/%s", cityID, building) }

func (c *pctx) rememberCell(cityID int64, building string, cell int) {
	if c.placeHint == nil {
		c.placeHint = map[string]int{}
	}
	c.placeHint[hintKey(cityID, building)] = cell
}

func hasJobFor(jobs []Job, building string) bool {
	for _, j := range jobs {
		if j.Village == nil && j.Item == building {
			return true
		}
	}
	return false
}

// occupiedCells are the cells that hold a building or are reserved by a queued build job.
func (c *pctx) occupiedCells(ci *City) (map[int]bool, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT k.cell_index FROM city_buildings b JOIN city_cells k ON k.id=b.cell_id WHERE b.city_id=$1
		UNION SELECT cell_index FROM jobs WHERE city_id=$1 AND kind='build' AND status='queued' AND cell_index IS NOT NULL`, ci.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	occ := map[int]bool{}
	for rows.Next() {
		var idx int
		if err := rows.Scan(&idx); err != nil {
			return nil, err
		}
		occ[idx] = true
	}
	return occ, rows.Err()
}

// chooseCell validates the chosen cell, or picks the lowest fitting free cell when none is chosen.
func (c *pctx) chooseCell(ci *City, building string, chosen *int) (int, error) {
	cells, err := c.cellCount(ci)
	if err != nil {
		return 0, err
	}
	plan, err := c.loadPlan(ci)
	if err != nil {
		return 0, err
	}
	occ, err := c.occupiedCells(ci)
	if err != nil {
		return 0, err
	}
	if chosen == nil {
		return c.pickCell(building, plan, occ, cells)
	}
	idx := *chosen
	switch {
	case idx < 0 || idx >= cells:
		return 0, rule("cell_out_of_range", "the city has cells 0 to %d", cells-1)
	case occ[idx]:
		return 0, rule("cell_occupied", "the cell is taken")
	case !c.cellFits(building, plan[idx]):
		return 0, rule("cell_unavailable", "this building cannot stand on that cell")
	}
	return idx, nil
}
