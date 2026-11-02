package game

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// Buildings on the cells of an outer estate (ML-M02 slice 11, GAME_RULES R-EST-5, PROPOSED P-079..P-084).
// Cell slots: the start buildings take slots 0..S-1 in id order, new buildings take S..S+cells(level)-1.

func estateDef(p *pack.Loaded, kind string) *pack.EstateDef {
	for i := range p.Estates {
		if p.Estates[i].ID == kind {
			return &p.Estates[i]
		}
	}
	return nil
}

// estateSlots is the number of cell slots of an estate: its start buildings plus the cells of its level.
func estateSlots(d *pack.EstateDef, level int) int {
	cells := 0
	if level >= 1 && level <= len(d.Cells) {
		cells = d.Cells[level-1]
	}
	return len(d.StartBuildings) + cells
}

// estateCap is the highest level a building may reach on this estate type.
func estateCap(d *pack.EstateDef, b *pack.Building) int {
	if c, ok := d.BuildingCaps[b.ID]; ok {
		return min(c, b.MaxLevel)
	}
	return b.MaxLevel
}

// BuildEstate orders the next level of a building on a cell of an estate the player owns. The city of the route pays,
// holds the queue slot and shares the build queue. The cell stays reserved for the tenure until the order ends.
func (c *pctx) BuildEstate(ci *City, x, y, cell int, buildingID string) (*Job, error) {
	b := c.p.Building(buildingID)
	if b == nil {
		return nil, invalid("unknown building %q", buildingID)
	}
	if !c.usesEstates() {
		return nil, rule("not_an_estate", "this pack has no outer estates")
	}
	t, err := c.tile(x, y, true)
	if err != nil {
		return nil, err
	}
	if t.Owner == nil || *t.Owner != c.pl.ID {
		return nil, rule("not_owner", "you do not own this territory")
	}
	est, err := c.estateAt(x, y, true)
	if err != nil {
		return nil, err
	}
	if est == nil {
		return nil, rule("not_an_estate", "no estate stands on this tile")
	}
	var tenure int64
	if err := c.tx.QueryRow(c.ctx, `SELECT id FROM estate_tenures WHERE estate_id=$1 AND ended_at IS NULL AND player_id=$2 FOR UPDATE`, est.ID, c.pl.ID).Scan(&tenure); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, rule("not_owner", "you do not own this territory")
		}
		return nil, err
	}
	d := estateDef(c.p, est.Kind)
	if d == nil {
		return nil, fmt.Errorf("estate %d has the unknown kind %q", est.ID, est.Kind)
	}
	if cell < 0 || cell >= estateSlots(d, est.Level) {
		return nil, rule("estate_cell_out_of_range", "this estate has no such cell")
	}
	var cur string
	var level int
	err = c.tx.QueryRow(c.ctx, `SELECT building_id, level FROM estate_buildings WHERE estate_id=$1 AND cell_index=$2 FOR UPDATE`, est.ID, cell).Scan(&cur, &level)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if level > 0 && cur != b.ID {
		return nil, rule("cell_occupied", "another building stands on this cell")
	}
	start := d.StartBuildings[b.ID] > 0
	if level == 0 && (cell < len(d.StartBuildings) || !slices.Contains(d.AllowedBuildings, b.ID)) ||
		level > 0 && !start && !slices.Contains(d.AllowedBuildings, b.ID) {
		return nil, rule("building_not_for_estate", "this building cannot stand on this estate")
	}
	if level >= estateCap(d, b) {
		return nil, rule("max_level", "building is at the maximum level of this estate")
	}
	var queued int
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM jobs WHERE estate_tenure_id=$1 AND estate_cell=$2 AND status='queued'`, tenure, cell).Scan(&queued); err != nil {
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
	// An order that would end after the estate does could never be applied (P-081): refuse it now.
	from := queueEnd(c.now, jobs)
	if !from.Add(time.Duration(n.Seconds) * time.Second).Before(est.ExpiresAt) {
		return nil, rule("estate_ends_too_soon", "the estate ends before this building would be done")
	}
	if err := c.spend(ci, res, "build", fmt.Sprintf("estate:%d:%d:%s:%d", est.ID, cell, b.ID, n.Level)); err != nil {
		return nil, err
	}
	j, err := c.insertJob(ci, "build", b.ID, n.Level, 1, n.Cost, from, n.Seconds)
	if err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET estate_tenure_id=$2, estate_cell=$3 WHERE id=$1`, j.ID, tenure, cell); err != nil {
		if pgCode(err) == "23505" { // another order took the cell first
			return nil, rule("cell_occupied", "the cell is taken")
		}
		return nil, err
	}
	j.EstateTenureID, j.EstateCell = &tenure, &cell
	if premium > 0 {
		if err := c.debitPremium(premium, fmt.Sprintf("job:%d", j.ID)); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// completeEstateJob puts the finished building on its estate cell (event handler, idempotent: a level never goes down).
// When the tenure was closed or the estate is gone, the order is cancelled with the standard refund instead.
func (c *pctx) completeEstateJob(ci *City, j *Job) error {
	if j.EstateTenureID == nil || j.EstateCell == nil {
		return fmt.Errorf("estate job %d has no tenure or cell", j.ID)
	}
	var estateID int64
	var open, live bool
	err := c.tx.QueryRow(c.ctx, `SELECT t.estate_id, t.ended_at IS NULL, e.status='active' AND e.expires_at > $2
		FROM estate_tenures t JOIN estates e ON e.id=t.estate_id WHERE t.id=$1`, *j.EstateTenureID, c.now).Scan(&estateID, &open, &live)
	if err != nil {
		return err
	}
	if !open || !live {
		return c.cancelEstateJob(ci, j.ID)
	}
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO estate_buildings(estate_id, cell_index, building_id, level) VALUES ($1,$2,$3,$4)
		ON CONFLICT (estate_id, cell_index) DO UPDATE SET level = GREATEST(estate_buildings.level, EXCLUDED.level)
		WHERE estate_buildings.building_id = EXCLUDED.building_id`, estateID, *j.EstateCell, j.Item, j.Level); err != nil {
		return err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET status='done' WHERE id=$1`, j.ID); err != nil {
		return err
	}
	return notify(c.ctx, c.tx, c.pl.ID, "build_done", map[string]any{"item": j.Item, "level": j.Level, "quantity": 1, "cityId": ci.ID, "estateCell": *j.EstateCell})
}

// cancelEstateJob cancels one queued estate job with the standard refund. A job that is not queued is left alone.
func (c *pctx) cancelEstateJob(ci *City, jobID int64) error {
	var j Job
	var status string
	if err := c.tx.QueryRow(c.ctx, `SELECT id, kind, item_id, level, quantity, cost, starts_at, finishes_at, city_id, status FROM jobs WHERE id=$1 FOR UPDATE`, jobID).
		Scan(&j.ID, &j.Kind, &j.Item, &j.Level, &j.Quantity, &j.Cost, &j.StartsAt, &j.FinishesAt, &j.CityID, &status); err != nil {
		return err
	}
	if status != "queued" {
		return nil
	}
	_, err := c.cancelQueuedJob(ci, j)
	return err
}

// cancelEstateJobsOfTenure cancels every queued job of an ownership period (abandon, capture).
func (c *pctx) cancelEstateJobsOfTenure(tenureID int64) error {
	rows, err := c.tx.Query(c.ctx, `SELECT id, city_id FROM jobs WHERE estate_tenure_id=$1 AND status='queued' ORDER BY id`, tenureID)
	if err != nil {
		return err
	}
	type pair struct{ job, city int64 }
	var list []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.job, &p.city); err != nil {
			rows.Close()
			return err
		}
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sort.Slice(list, func(a, b int) bool { return list[a].job < list[b].job })
	for _, p := range list {
		ci := c.city(p.city)
		if ci == nil {
			continue // the city is gone: its jobs were cancelled with it
		}
		if err := c.cancelEstateJob(ci, p.job); err != nil {
			return err
		}
	}
	return nil
}

// EstateCellView is one cell slot of an estate. Cap is the highest level the estate allows for the building.
type EstateCellView struct {
	Index         int    `json:"index"`
	Building      string `json:"building,omitempty"`
	Level         int    `json:"level,omitempty"`
	Cap           int    `json:"cap,omitempty"`
	Start         bool   `json:"start,omitempty"` // a start building of the estate type
	Reserved      string `json:"reserved,omitempty"`
	ReservedLevel int    `json:"reservedLevel,omitempty"`
}

// EstateView lists the cells of an estate and the buildings a new cell may take.
type EstateView struct {
	Kind      string           `json:"kind"`
	Level     int              `json:"level"`
	ExpiresAt time.Time        `json:"expiresAt"`
	Allowed   []string         `json:"allowed"`
	Cells     []EstateCellView `json:"cells"`
}

// estateView returns the view of the live estate at a tile, or nil. Rows beyond the slots stay hidden.
func (c *pctx) estateView(x, y int) (*EstateView, error) {
	est, err := c.estateAt(x, y, false)
	if err != nil || est == nil {
		return nil, err
	}
	d := estateDef(c.p, est.Kind)
	if d == nil {
		return nil, nil
	}
	v := &EstateView{Kind: est.Kind, Level: est.Level, ExpiresAt: est.ExpiresAt, Allowed: append([]string{}, d.AllowedBuildings...), Cells: make([]EstateCellView, estateSlots(d, est.Level))}
	sort.Strings(v.Allowed)
	for i := range v.Cells {
		v.Cells[i].Index = i
	}
	rows, err := c.tx.Query(c.ctx, `SELECT cell_index, building_id, level FROM estate_buildings WHERE estate_id=$1`, est.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var cell, level int
		var id string
		if err := rows.Scan(&cell, &id, &level); err != nil {
			return nil, err
		}
		if cell >= len(v.Cells) {
			continue
		}
		cv := &v.Cells[cell]
		cv.Building, cv.Level, cv.Start = id, level, d.StartBuildings[id] > 0
		if b := c.p.Building(id); b != nil {
			cv.Cap = estateCap(d, b)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	jr, err := c.tx.Query(c.ctx, `SELECT j.estate_cell, j.item_id, j.level FROM jobs j JOIN estate_tenures t ON t.id=j.estate_tenure_id
		WHERE t.estate_id=$1 AND t.ended_at IS NULL AND j.status='queued'`, est.ID)
	if err != nil {
		return nil, err
	}
	defer jr.Close()
	for jr.Next() {
		var cell, level int
		var id string
		if err := jr.Scan(&cell, &id, &level); err != nil {
			return nil, err
		}
		if cell < len(v.Cells) {
			v.Cells[cell].Reserved, v.Cells[cell].ReservedLevel = id, level
			if b := c.p.Building(id); b != nil && v.Cells[cell].Cap == 0 {
				v.Cells[cell].Cap = estateCap(d, b)
			}
		}
	}
	return v, jr.Err()
}
