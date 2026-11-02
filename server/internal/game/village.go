package game

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// Villages of a city (ML-M02 slice 14, GAME_RULES R-CITY-11, PROPOSED P-028, P-030, P-064..P-066, P-076).
// A village belongs to one city. Its cells are not stored: params.villages.cells gives the deposit of each cell.

// VillageCellView is one cell of a village. Durability is 100 for a building that does not wear.
type VillageCellView struct {
	Index         int                  `json:"index"`
	Deposit       string               `json:"deposit,omitempty"`
	Building      string               `json:"building,omitempty"`
	Level         int                  `json:"level,omitempty"`
	Durability    int                  `json:"durability,omitempty"`
	Reserved      string               `json:"reserved,omitempty"` // the building under construction
	ReservedLevel int                  `json:"reservedLevel,omitempty"`
	Repairing     bool                 `json:"repairing,omitempty"` // a repair order is queued on this cell
	Options       []VillageBuildOption `json:"options"`
}

// VillageBuildOption carries the server-quoted next level for this exact village cell.
type VillageBuildOption struct {
	ID      string    `json:"id"`
	Next    *NextStep `json:"next,omitempty"`
	Blocked string    `json:"blocked,omitempty"`
}

// VillageView is one village of the city view.
type VillageView struct {
	Index int               `json:"index"`
	Cells []VillageCellView `json:"cells"`
}

// villageViews lists every village with its buildings and the cells reserved by queued village jobs.
func (c *pctx) villageViews(ci *City, buildJobs []Job) ([]VillageView, error) {
	vp := c.p.Params.Villages
	if vp == nil {
		return nil, nil
	}
	out := make([]VillageView, vp.Count)
	for v := range out {
		out[v] = VillageView{Index: v, Cells: make([]VillageCellView, len(vp.Cells))}
		for i, dep := range vp.Cells {
			out[v].Cells[i] = VillageCellView{Index: i, Deposit: dep}
		}
	}
	rows, err := c.tx.Query(c.ctx, `SELECT village, cell, building_id, level, durability, decay_since FROM village_buildings WHERE city_id=$1`, ci.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v, cell, level, dur int
		var b string
		var since *time.Time
		if err := rows.Scan(&v, &cell, &b, &level, &dur, &since); err != nil {
			return nil, err
		}
		if since != nil { // the gate is shut: the stored value is the one at decay_since
			dur = rules.Durability(dur, *since, c.now, c.worldSpeed(), vp.DecaySeconds)
		}
		if v < vp.Count && cell < len(vp.Cells) { // a row outside the pack (the pack shrank) stays hidden
			out[v].Cells[cell].Building, out[v].Cells[cell].Level, out[v].Cells[cell].Durability = b, level, dur
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, j := range buildJobs {
		if j.Village != nil && j.VillageCell != nil && *j.Village < vp.Count && *j.VillageCell < len(vp.Cells) {
			if j.Repair {
				out[*j.Village].Cells[*j.VillageCell].Repairing = true
				continue
			}
			out[*j.Village].Cells[*j.VillageCell].Reserved, out[*j.Village].Cells[*j.VillageCell].ReservedLevel = j.Item, j.Level
		}
	}
	block := ""
	if vp.RequiresTech != "" && c.pl.Techs[vp.RequiresTech] < 1 {
		block = "village_tech_required"
	}
	if block == "" {
		if l := c.p.Params.CityLayout; l != nil && l.LevelBuilding != "" && ci.Buildings[l.LevelBuilding] < c.cityLevelLimit(ci) {
			block = "village_hall_level"
		}
	}
	if block == "" && c.p.Params.Gate != nil && ci.GateState != "open" {
		block = "gate_not_open"
	}
	for vi := range out {
		for cellIndex := range out[vi].Cells {
			cell := &out[vi].Cells[cellIndex]
			cell.Options = []VillageBuildOption{}
			if cell.Reserved != "" {
				continue
			}
			for _, buildingID := range vp.Buildings {
				if cell.Building != "" && cell.Building != buildingID {
					continue
				}
				b := c.p.Building(buildingID)
				if b == nil || !pack.Allowed(b.Races, c.pl.Race) || !c.cellFits(buildingID, cellInfo{deposit: cell.Deposit}) {
					continue
				}
				next := c.buildStepAt(ci, b, cell.Level, buildJobs)
				option := VillageBuildOption{ID: buildingID, Next: next, Blocked: block}
				if next != nil && block != "" {
					copy := *next
					copy.Blocked = block
					option.Next = &copy
				}
				cell.Options = append(cell.Options, option)
			}
		}
	}
	return out, nil
}

// cityLevelLimit is the highest level the central building may have in this city (P-030).
func (c *pctx) cityLevelLimit(ci *City) int {
	l := c.p.Params.CityLayout
	if ci.IsCapital {
		return len(l.MaxByLevel)
	}
	return ci.FieldLevel
}

// BuildVillage orders the next level of a building on a village cell. The order is paid at once, shares the build
// queue of the city and reserves the cell until it ends. The city must be at its level limit and the gate open.
func (c *pctx) BuildVillage(ci *City, village, cell int, buildingID string) (*Job, error) {
	vp := c.p.Params.Villages
	if vp == nil {
		return nil, rule("villages_unavailable", "this pack has no villages")
	}
	if village < 0 || village >= vp.Count || cell < 0 || cell >= len(vp.Cells) {
		return nil, rule("village_out_of_range", "no such village cell")
	}
	b := c.p.Building(buildingID)
	if b == nil {
		return nil, invalid("unknown building %q", buildingID)
	}
	if !slices.Contains(vp.Buildings, b.ID) {
		return nil, rule("building_not_for_village", "this building cannot stand in a village")
	}
	if vp.RequiresTech != "" && c.pl.Techs[vp.RequiresTech] < 1 {
		return nil, rule("village_tech_required", "research the science of villages first")
	}
	if l := c.p.Params.CityLayout; l != nil && l.LevelBuilding != "" && ci.Buildings[l.LevelBuilding] < c.cityLevelLimit(ci) {
		return nil, rule("village_hall_level", "the central building must be at the limit of the city")
	}
	if c.p.Params.Gate != nil && ci.GateState != "open" {
		return nil, rule("gate_not_open", "open the gate to build in a village")
	}
	if !c.cellFits(b.ID, cellInfo{deposit: vp.Cells[cell]}) {
		return nil, rule("cell_unavailable", "the building does not fit this cell")
	}
	var cur string
	var level int
	err := c.tx.QueryRow(c.ctx, `SELECT building_id, level FROM village_buildings WHERE city_id=$1 AND village=$2 AND cell=$3`, ci.ID, village, cell).Scan(&cur, &level)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if level > 0 && cur != b.ID {
		return nil, rule("cell_occupied", "another building stands on this cell")
	}
	var queued int
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM jobs WHERE city_id=$1 AND village=$2 AND village_cell=$3 AND status='queued'`, ci.ID, village, cell).Scan(&queued); err != nil {
		return nil, err
	}
	if queued > 0 {
		return nil, rule("cell_occupied", "the cell has an order in the queue")
	}
	jobs, err := c.openJobs(ci.ID, "build")
	if err != nil {
		return nil, err
	}
	n := c.buildStepAt(ci, b, level, jobs)
	if n == nil {
		return nil, rule("max_level", "building is at maximum level")
	}
	res, premium := c.splitPremium(n.Cost)
	if err := blockedErr(n); err != nil {
		if e, ok := AsError(err); ok && e.Code == "insufficient_resources" {
			e.Details = map[string]any{"missing": rules.Missing(ci.Res, res)}
		}
		return nil, err
	}
	if err := c.spend(ci, res, "build", fmt.Sprintf("village:%d:%d:%s:%d", village, cell, b.ID, n.Level)); err != nil {
		return nil, err
	}
	j, err := c.insertJob(ci, "build", b.ID, n.Level, 1, n.Cost, queueEnd(c.now, jobs), n.Seconds)
	if err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET village=$2, village_cell=$3 WHERE id=$1`, j.ID, village, cell); err != nil {
		if pgCode(err) == "23505" { // another order took the cell first
			return nil, rule("cell_occupied", "the cell is taken")
		}
		return nil, err
	}
	j.Village, j.VillageCell = &village, &cell
	if premium > 0 {
		if err := c.debitPremium(premium, fmt.Sprintf("job:%d", j.ID)); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// completeVillageJob puts the finished building on its village cell (idempotent: a level never goes down).
func (c *pctx) completeVillageJob(ci *City, j *Job) error {
	if j.VillageCell == nil {
		return fmt.Errorf("village job %d has no cell", j.ID)
	}
	if j.Repair {
		return c.completeVillageRepair(ci, j)
	}
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO village_buildings(city_id, village, cell, building_id, level) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (city_id, village, cell) DO UPDATE SET level = GREATEST(village_buildings.level, EXCLUDED.level)
		WHERE village_buildings.building_id = EXCLUDED.building_id`, ci.ID, *j.Village, *j.VillageCell, j.Item, j.Level); err != nil {
		return err
	}
	return c.refreshVillages(ci)
}

// villagesWork tells whether village buildings produce in this gate state (P-076). A pack without gates always works.
func villagesWork(p *pack.Loaded, gate string) bool {
	return p.Params.Gate == nil || gate == "open" || gate == "closing"
}

// refreshVillages reloads the village buildings of the city into the economy cache. Every handler that changes
// a village building calls it; the economy is advanced to the event time before the handler runs.
func (c *pctx) refreshVillages(ci *City) error {
	ci.villages = nil
	if c.p.Params.Villages == nil {
		return nil
	}
	rows, err := c.tx.Query(c.ctx, `SELECT building_id, level, durability FROM village_buildings WHERE city_id=$1 ORDER BY village, cell`, ci.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var vb rules.VillageBuilding
		if err := rows.Scan(&vb.ID, &vb.Level, &vb.Durability); err != nil {
			return err
		}
		ci.villages = append(ci.villages, vb)
	}
	return rows.Err()
}

// cancelVillageJobs cancels every queued village order of the city with the standard refund (P-033).
func (c *pctx) cancelVillageJobs(ci *City) error {
	if c.p.Params.Villages == nil {
		return nil
	}
	jobs, err := c.openJobs(ci.ID, "build")
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if j.Village == nil {
			continue
		}
		if _, err := c.cancelQueuedJob(ci, j); err != nil {
			return err
		}
	}
	return nil
}
