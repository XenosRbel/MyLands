package game

import (
	"fmt"
	"time"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

type Job struct {
	ID         int64        `json:"id"`
	Kind       string       `json:"kind"`
	Item       string       `json:"item"`
	Level      int          `json:"level"`
	Quantity   int64        `json:"quantity"`
	Cost       pack.Amounts `json:"cost"`
	StartsAt   time.Time    `json:"startsAt"`
	FinishesAt time.Time    `json:"finishesAt"`
	CityID     int64        `json:"cityId"`
	CellIndex  *int         `json:"cell,omitempty"` // cell reserved for a new building
	// Village and VillageCell name the village cell of a village job; Repair marks a repair (ML-M02, R-CITY-11).
	Village     *int `json:"village,omitempty"`
	VillageCell *int `json:"villageCell,omitempty"`
	Repair      bool `json:"repair,omitempty"`
	// EstateTenureID and EstateCell name the cell of an outer estate under construction (ML-M02 slice 11).
	EstateTenureID *int64 `json:"-"`
	EstateCell     *int   `json:"estateCell,omitempty"`
}

// cityBuild tells whether the job builds something of the city itself: not a village cell, not an estate cell.
// Every check that counts the buildings or the cells of the city must use it.
func (j Job) cityBuild() bool { return j.Village == nil && j.EstateCell == nil }

type NextStep struct {
	Level      int                `json:"level"`
	Cost       pack.Amounts       `json:"cost"`
	Crystals   pack.Amounts       `json:"crystals,omitempty"`
	Seconds    int64              `json:"seconds"`
	Unmet      []pack.Requirement `json:"unmet"`
	Affordable bool               `json:"affordable"`
	Blocked    string             `json:"blocked,omitempty"` // machine-readable reason the action is unavailable
}

type BuildingView struct {
	ID          string    `json:"id"`
	Level       int       `json:"level"`
	TargetLevel int       `json:"targetLevel"` // after queued upgrades
	MaxLevel    int       `json:"maxLevel"`
	Next        *NextStep `json:"next,omitempty"`
}

type TechView struct {
	ID          string    `json:"id"`
	Level       int       `json:"level"`
	TargetLevel int       `json:"targetLevel"`
	MaxLevel    int       `json:"maxLevel"`
	Next        *NextStep `json:"next,omitempty"`
}

type UnitView struct {
	ID        string             `json:"id"`
	Count     int64              `json:"count"`
	Trainable bool               `json:"trainable"`
	Unmet     []pack.Requirement `json:"unmet"`
	Seconds   int64              `json:"secondsEach"`
	Blocked   string             `json:"blocked,omitempty"`
}

type CityView struct {
	City       *City              `json:"city"`
	Resources  pack.Amounts       `json:"resources"`
	Rates      rules.Rates        `json:"rates"`
	ServerTime time.Time          `json:"serverTime"`
	Buildings  []BuildingView     `json:"buildings"`
	Techs      []TechView         `json:"techs"`
	Units      []UnitView         `json:"units"`
	Queues     map[string][]Job   `json:"queues"`
	Away       map[string]int64   `json:"unitsAway"`
	Foreign    []StationedGroup   `json:"foreignTroops"`
	Mods       map[string]float64 `json:"modifiers"`
	Gate       *GateView          `json:"gate,omitempty"`
	Level      int                `json:"level"`          // city level (central building), 0 without layout
	FieldLevel int                `json:"fieldLevel"`     // highest level the field allows
	Cells      int                `json:"cells"`          // open building cells, 0 without layout
	MaxCells   int                `json:"maxCells"`       // cell maximum after science expansion
	Plan       []CellView         `json:"plan,omitempty"` // every cell with its kind, deposit and building
	Villages   []VillageView      `json:"villages,omitempty"`
	Terrain    string             `json:"terrain,omitempty"`
}

// CellView is one cell of the city plan. The citadel stands outside the cells and is not listed.
type CellView struct {
	Index    int    `json:"index"`
	Kind     string `json:"kind"` // plain | deposit | dead
	Deposit  string `json:"deposit,omitempty"`
	Building string `json:"building,omitempty"`
	// Reserved is the building under construction on this cell.
	Reserved string `json:"reserved,omitempty"`
	// TerraformUntil is set on a dead cell that the Terraformer is freeing.
	TerraformUntil    *time.Time `json:"terraformUntil,omitempty"`
	EligibleBuildings []string   `json:"eligibleBuildings"`
}

type GateView struct {
	State     string     `json:"state"`
	ChangesAt *time.Time `json:"changesAt,omitempty"`
}

type StationedGroup struct {
	MissionID int64            `json:"missionId"`
	PlayerID  int64            `json:"playerId"`
	Player    string           `json:"player"`
	Units     map[string]int64 `json:"units"`
}

func (c *pctx) unmet(ci *City, reqs []pack.Requirement) []pack.Requirement {
	out := []pack.Requirement{}
	for _, r := range reqs {
		switch r.Type {
		case "building":
			if ci.Buildings[r.ID] < r.Level {
				out = append(out, r)
			}
		case "tech":
			if c.pl.Techs[r.ID] < r.Level {
				out = append(out, r)
			}
		case "race":
			if c.pl.Race != r.ID {
				out = append(out, r)
			}
		}
	}
	return out
}

func (c *pctx) openJobs(cityID int64, kind string) ([]Job, error) {
	q := `SELECT id, kind, item_id, level, quantity, cost, starts_at, finishes_at, city_id, cell_index, village, village_cell, repair, estate_tenure_id, estate_cell FROM jobs WHERE status='queued' AND kind=$2 AND `
	arg := cityID
	if kind == "research" {
		q += `player_id=$1`
		arg = c.pl.ID
	} else {
		q += `city_id=$1`
	}
	rows, err := c.tx.Query(c.ctx, q+` ORDER BY finishes_at, id`, arg, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.Kind, &j.Item, &j.Level, &j.Quantity, &j.Cost, &j.StartsAt, &j.FinishesAt, &j.CityID, &j.CellIndex, &j.Village, &j.VillageCell, &j.Repair, &j.EstateTenureID, &j.EstateCell); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func targetLevel(cur int, jobs []Job, item string) int {
	t := cur
	for _, j := range jobs {
		if j.cityBuild() && j.Item == item && j.Level > t { // a village or estate job never raises a city building
			t = j.Level
		}
	}
	return t
}

func queueEnd(now time.Time, jobs []Job) time.Time {
	end := now
	for _, j := range jobs {
		if j.FinishesAt.After(end) {
			end = j.FinishesAt
		}
	}
	return end
}

func (c *pctx) worldSpeed() float64 { return c.p.Params.WorldSpeed }

func (c *pctx) buildStep(ci *City, b *pack.Building, jobs []Job) *NextStep {
	return c.buildStepAt(ci, b, targetLevel(ci.Buildings[b.ID], jobs, b.ID), jobs)
}

// buildStepAt prices and checks the level above tl. The queue is shared by city and village jobs.
func (c *pctx) buildStepAt(ci *City, b *pack.Building, tl int, jobs []Job) *NextStep {
	if tl >= b.MaxLevel {
		return nil
	}
	lvl := tl + 1
	cost, crystals, dur, durLevel := rules.CostAt(b.Cost, lvl), pack.Amounts(nil), b.Time, lvl
	if row := c.p.BuildingLevelRow(b.ID, lvl); row != nil { // the level table is the source of the cost (ML-M05)
		cost, crystals = row.Cost, row.Crystals
		if row.TimeSeconds > 0 {
			dur, durLevel = pack.Duration{BaseSeconds: int(row.TimeSeconds), Growth: 1}, 1
		}
	}
	res, premium := c.splitPremium(cost)
	n := &NextStep{Level: lvl, Cost: cost, Crystals: crystals, Unmet: c.unmet(ci, b.Requires),
		Seconds: rules.DurationAt(dur, durLevel, c.cityMods(ci).TimeFactor("build_time"), c.profileSpeed(paramBuildSpeed))}
	bal, err := c.premiumBalance()
	if err != nil {
		bal = 0
	}
	n.Affordable = rules.CanAfford(ci.Res, res) && bal >= premium && len(crystals) == 0
	switch {
	case !pack.Allowed(b.Races, c.pl.Race):
		n.Blocked = "race"
	case len(n.Unmet) > 0:
		n.Blocked = "requirements"
	case len(jobs) >= c.p.Params.BuildQueueMax:
		n.Blocked = "queue_full"
	case len(crystals) > 0: // crystal stock and spending come with slice B2
		n.Blocked = "crystals"
	case !rules.CanAfford(ci.Res, res):
		n.Blocked = "resources"
	case bal < premium:
		n.Blocked = "premium"
	}
	return n
}

func (c *pctx) techStep(ci *City, t *pack.Tech, jobs []Job) *NextStep {
	tl := targetLevel(c.pl.Techs[t.ID], jobs, t.ID)
	if tl >= t.MaxLevel {
		return nil
	}
	lvl := tl + 1
	cost := rules.CostAt(t.Cost, lvl)
	n := &NextStep{Level: lvl, Cost: cost, Unmet: c.unmet(ci, t.Requires),
		Seconds:    rules.DurationAt(t.Time, lvl, c.cityMods(ci).TimeFactor("research_time"), c.worldSpeed()),
		Affordable: rules.CanAfford(ci.Res, cost)}
	switch {
	case !pack.Allowed(t.Races, c.pl.Race):
		n.Blocked = "race"
	case c.exclusiveTaken(t, jobs) != "":
		n.Blocked = "specialisation_taken"
	case len(n.Unmet) > 0:
		n.Blocked = "requirements"
	case len(jobs) >= c.p.Params.ResearchQueueMax:
		n.Blocked = "queue_full"
	case !n.Affordable:
		n.Blocked = "resources"
	}
	return n
}

// clearOtherExclusive removes earlier completed paths from the same group.
// This preserves one active specialisation per player.
func (c *pctx) clearOtherExclusive(t *pack.Tech) bool {
	if t == nil || t.ExclusiveGroup == "" {
		return false
	}
	changed := false
	for _, other := range c.p.Techs {
		if other.ID != t.ID && other.ExclusiveGroup == t.ExclusiveGroup && c.pl.Techs[other.ID] > 0 {
			delete(c.pl.Techs, other.ID)
			changed = true
		}
	}
	if changed {
		c.recomputeMods()
	}
	return changed
}

// exclusiveTaken returns the tech of the same exclusive group already
// researched or queued (specialisations are mutually exclusive), or "".
func (c *pctx) exclusiveTaken(t *pack.Tech, jobs []Job) string {
	if t.ExclusiveGroup == "" {
		return ""
	}
	for _, o := range c.p.Techs {
		if o.ID == t.ID || o.ExclusiveGroup != t.ExclusiveGroup {
			continue
		}
		// A completed calling can be replaced by studying a new calling.
		// Prevent concurrent paths in the research queue.
		for _, j := range jobs {
			if j.Item == o.ID {
				return o.ID
			}
		}
	}
	return ""
}

// View builds the full city screen model.
func (c *pctx) View(ci *City) (*CityView, error) {
	v := &CityView{City: ci, Resources: rules.Whole(ci.Res), Rates: c.rates(ci), ServerTime: c.now,
		Queues: map[string][]Job{}, Away: map[string]int64{}, Mods: c.cityMods(ci).Snapshot()}
	if c.p.Params.Gate != nil {
		v.Gate = gateView(ci)
	}
	if l := c.p.Params.CityLayout; l != nil {
		if err := c.tx.QueryRow(c.ctx, `SELECT terrain FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3`, c.pl.WorldID, ci.X, ci.Y).Scan(&v.Terrain); err != nil {
			return nil, err
		}
		cells, err := c.cellCount(ci)
		if err != nil {
			return nil, err
		}
		v.Level, v.FieldLevel, v.Cells, v.MaxCells = rules.CityLevel(l, ci.Buildings), ci.FieldLevel, cells, max(rules.MaxExpandedCells(l), cells)
		if v.Plan, err = c.cellPlanView(ci, cells); err != nil {
			return nil, err
		}
	}
	for _, k := range []string{"build", "research", "train"} {
		j, err := c.openJobs(ci.ID, k)
		if err != nil {
			return nil, err
		}
		v.Queues[k] = j
	}
	villages, err := c.villageViews(ci, v.Queues["build"])
	if err != nil {
		return nil, err
	}
	v.Villages = villages
	for i := range c.p.Buildings {
		b := &c.p.Buildings[i]
		if !pack.Allowed(b.Races, c.pl.Race) {
			continue
		}
		v.Buildings = append(v.Buildings, BuildingView{ID: b.ID, Level: ci.Buildings[b.ID], MaxLevel: b.MaxLevel,
			TargetLevel: targetLevel(ci.Buildings[b.ID], v.Queues["build"], b.ID), Next: c.buildStep(ci, b, v.Queues["build"])})
	}
	for i := range c.p.Techs {
		t := &c.p.Techs[i]
		if !pack.Allowed(t.Races, c.pl.Race) {
			continue
		}
		v.Techs = append(v.Techs, TechView{ID: t.ID, Level: c.pl.Techs[t.ID], MaxLevel: t.MaxLevel,
			TargetLevel: targetLevel(c.pl.Techs[t.ID], v.Queues["research"], t.ID), Next: c.techStep(ci, t, v.Queues["research"])})
	}
	for i := range c.p.Units {
		u := &c.p.Units[i]
		if u.TrainedIn == "" || !pack.Allowed(u.Races, c.pl.Race) {
			continue
		}
		uv := UnitView{ID: u.ID, Count: ci.Units[u.ID], Unmet: c.unmet(ci, u.Requires),
			Seconds: rules.DurationAt(pack.Duration{BaseSeconds: u.TrainSeconds, Growth: 1}, 1, c.cityMods(ci).TimeFactor("train_time"), c.profileSpeed(paramTrainSpeed))}
		switch {
		case ci.Buildings[u.TrainedIn] < 1:
			uv.Blocked = "building"
			uv.Unmet = append(uv.Unmet, pack.Requirement{Type: "building", ID: u.TrainedIn, Level: 1})
		case len(uv.Unmet) > 0:
			uv.Blocked = "requirements"
		case len(v.Queues["train"]) >= c.p.Params.TrainQueueMax:
			uv.Blocked = "queue_full"
		}
		uv.Trainable = uv.Blocked == ""
		v.Units = append(v.Units, uv)
	}
	rows, err := c.tx.Query(c.ctx, `SELECT units FROM missions WHERE from_city_id=$1 AND status <> 'done'`, ci.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u map[string]int64
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, err
		}
		for k, n := range u {
			v.Away[k] += n
		}
	}
	rows.Close()
	v.Foreign, err = stationedAtCity(c, ci.ID)
	// Lists are never null in JSON: a pack without units or techs (mylands) would otherwise send null.
	if v.Buildings == nil {
		v.Buildings = []BuildingView{}
	}
	if v.Techs == nil {
		v.Techs = []TechView{}
	}
	if v.Units == nil {
		v.Units = []UnitView{}
	}
	if v.Foreign == nil {
		v.Foreign = []StationedGroup{}
	}
	return v, err
}

func gateView(ci *City) *GateView {
	return &GateView{State: ci.GateState, ChangesAt: ci.GateChangesAt}
}

// SetGate starts one configured transition while the owning player and city
// are locked and settled (GAME_RULES R-CITY-4, R-TIME-1, R-TIME-4).
func (c *pctx) SetGate(ci *City, open bool) (*GateView, error) {
	ruleset := c.p.Params.Gate
	if ruleset == nil {
		return nil, rule("gate_not_available", "this world has no city gates")
	}
	if ci.GateState == "opening" || ci.GateState == "closing" {
		return nil, conflict("gate_transition_in_progress", "gate transition is already in progress")
	}
	target, transition := "closed", "closing"
	seconds := ruleset.CloseSeconds
	if raceSeconds := ruleset.CloseSecondsByRace[c.pl.Race]; raceSeconds > 0 {
		seconds = raceSeconds
	}
	if open {
		target, transition = "open", "opening"
		seconds = ruleset.OpenSeconds
	}
	if ci.GateState == target {
		return nil, conflict("gate_already_in_state", "gate is already %s", target)
	}
	duration := rules.DurationAt(pack.Duration{BaseSeconds: seconds, Growth: 1}, 1, 1, c.worldSpeed())
	due := c.now.Add(time.Duration(duration) * time.Second)
	if !open { // P-033: a closing gate stops the work in the villages
		if err := c.cancelVillageJobs(ci); err != nil {
			return nil, err
		}
	}
	ci.GateState = transition
	ci.GateChangesAt = &due
	if err := schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "gate", ci.ID, due); err != nil {
		return nil, err
	}
	return gateView(ci), nil
}

// completeGate applies the idempotent scheduled transition (GAME_RULES R-CITY-4).
func (c *pctx) completeGate(cityID int64) error {
	ci := c.city(cityID)
	if ci == nil {
		return nil
	}
	var after func(*City) error // the wear of village buildings follows the gate (R-CITY-11)
	switch ci.GateState {
	case "opening":
		ci.GateState, after = "open", c.foldVillageDecay
	case "closing":
		ci.GateState, after = "closed", c.startVillageDecay
	default:
		return nil
	}
	ci.GateChangesAt = nil
	return after(ci)
}

func stationedAtCity(c *pctx, cityID int64) ([]StationedGroup, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT m.id, m.player_id, p.name, m.units FROM missions m JOIN players p ON p.id=m.player_id
		WHERE m.target_city_id=$1 AND m.status='stationed' ORDER BY m.id`, cityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StationedGroup{}
	for rows.Next() {
		var g StationedGroup
		if err := rows.Scan(&g.MissionID, &g.PlayerID, &g.Player, &g.Units); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (c *pctx) insertJob(ci *City, kind, item string, level int, qty int64, cost pack.Amounts, start time.Time, seconds int64) (*Job, error) {
	j := &Job{Kind: kind, Item: item, Level: level, Quantity: qty, Cost: cost, StartsAt: start,
		FinishesAt: start.Add(time.Duration(seconds) * time.Second), CityID: ci.ID}
	err := c.tx.QueryRow(c.ctx, `INSERT INTO jobs(world_id, player_id, city_id, kind, item_id, level, quantity, cost, starts_at, finishes_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
		c.pl.WorldID, c.pl.ID, ci.ID, kind, item, level, qty, cost, j.StartsAt, j.FinishesAt).Scan(&j.ID)
	if err != nil {
		return nil, err
	}
	return j, schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "job", j.ID, j.FinishesAt)
}

func blockedErr(n *NextStep) error {
	switch n.Blocked {
	case "":
		return nil
	case "resources":
		e := rule("insufficient_resources", "not enough resources")
		return e
	case "requirements":
		e := rule("requirements_not_met", "requirements not met")
		e.Details = map[string]any{"unmet": n.Unmet}
		return e
	case "premium":
		return rule("insufficient_premium", "not enough pearls in the wallet")
	case "crystals":
		return rule("crystals_required", "this level needs crystals")
	case "queue_full":
		return rule("queue_full", "queue is full")
	case "race":
		return rule("race_forbidden", "not available for your race")
	case "specialisation_taken":
		return rule("specialisation_taken", "another specialisation of this group is already chosen")
	}
	return rule(n.Blocked, "action unavailable")
}

// Build queues the next level of a building (GAME_RULES R-BLD-1..6). A new building gets the lowest fitting cell.
func (c *pctx) Build(ci *City, buildingID string) (*Job, error) {
	return c.BuildAt(ci, buildingID, nil)
}

// BuildAt queues the next level of a building. For a new building the player may choose the cell (customer
// request); the cell is reserved while the job is queued (R-CITY-10). An upgrade and the citadel take no cell.
func (c *pctx) BuildAt(ci *City, buildingID string, cell *int) (*Job, error) {
	b := c.p.Building(buildingID)
	if b == nil {
		return nil, invalid("unknown building %q", buildingID)
	}
	jobs, err := c.openJobs(ci.ID, "build")
	if err != nil {
		return nil, err
	}
	n := c.buildStep(ci, b, jobs)
	if n == nil {
		return nil, rule("max_level", "building is at maximum level")
	}
	if l := c.p.Params.CityLayout; l != nil && !ci.IsCapital && l.LevelBuilding == b.ID {
		if rules.CheckCityLevelUpgrade(n.Level, ci.FieldLevel) != nil {
			return nil, rule("city_level_limit", "the field of this city allows level %d at most", ci.FieldLevel)
		}
	}
	newBuilding := ci.Buildings[b.ID] == 0 && !hasJobFor(jobs, b.ID) && !c.isCitadel(b.ID)
	if cell != nil && !newBuilding {
		return nil, rule("cell_not_needed", "an upgrade and the citadel take no cell")
	}
	if cell != nil && !(c.kindsEnabled() && ci.CellsRolled) {
		return nil, rule("cell_choice_unavailable", "this pack has no cells to choose from")
	}
	if err := c.checkFreeCell(ci, b.ID, jobs); err != nil {
		return nil, err
	}
	reserve := -1
	if newBuilding && c.kindsEnabled() && ci.CellsRolled {
		var err error
		if reserve, err = c.chooseCell(ci, b.ID, cell); err != nil {
			return nil, err
		}
	}
	res, premium := c.splitPremium(n.Cost)
	if err := blockedErr(n); err != nil {
		if e, ok := AsError(err); ok && e.Code == "insufficient_resources" {
			e.Details = map[string]any{"missing": rules.Missing(ci.Res, res)}
		}
		return nil, err
	}
	if err := c.spend(ci, res, "build", fmt.Sprintf("%s:%d", b.ID, n.Level)); err != nil {
		return nil, err
	}
	j, err := c.insertJob(ci, "build", b.ID, n.Level, 1, n.Cost, queueEnd(c.now, jobs), n.Seconds)
	if err != nil {
		return nil, err
	}
	if reserve >= 0 {
		if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET cell_index=$2 WHERE id=$1`, j.ID, reserve); err != nil {
			if pgCode(err) == "23505" { // another order took the cell first
				return nil, rule("cell_occupied", "the cell is taken")
			}
			return nil, err
		}
		j.CellIndex = &reserve
	}
	if premium > 0 { // the job id makes the ledger ref unique even when a cancelled level is built again
		if err := c.debitPremium(premium, fmt.Sprintf("job:%d", j.ID)); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// Research queues the next level of a technology (player-wide effect).
func (c *pctx) Research(ci *City, techID string) (*Job, error) {
	t := c.p.Tech(techID)
	if t == nil {
		return nil, invalid("unknown technology %q", techID)
	}
	jobs, err := c.openJobs(ci.ID, "research")
	if err != nil {
		return nil, err
	}
	n := c.techStep(ci, t, jobs)
	if n == nil {
		return nil, rule("max_level", "technology is at maximum level")
	}
	if err := blockedErr(n); err != nil {
		if e, ok := AsError(err); ok && e.Code == "insufficient_resources" {
			e.Details = map[string]any{"missing": rules.Missing(ci.Res, n.Cost)}
		}
		return nil, err
	}
	if err := c.spend(ci, n.Cost, "research", fmt.Sprintf("%s:%d", t.ID, n.Level)); err != nil {
		return nil, err
	}
	// Changing a specialisation cancels the previous one when research begins.
	// This is atomic with the new research order and resource spend.
	c.clearOtherExclusive(t)
	return c.insertJob(ci, "research", t.ID, n.Level, 1, n.Cost, queueEnd(c.now, jobs), n.Seconds)
}

// MaxTrainBatch bounds a single training order.
const MaxTrainBatch = 100000

// Train queues a batch of units; the batch completes at once (GAME_RULES R-ARMY-2).
func (c *pctx) Train(ci *City, unitID string, qty int64) (*Job, error) {
	u := c.p.Unit(unitID)
	if u == nil || u.TrainedIn == "" {
		return nil, invalid("unknown or untrainable unit %q", unitID)
	}
	if qty < 1 || qty > MaxTrainBatch {
		return nil, invalid("quantity must be in [1, %d]", MaxTrainBatch)
	}
	if !pack.Allowed(u.Races, c.pl.Race) {
		return nil, rule("race_forbidden", "not available for your race")
	}
	if ci.Buildings[u.TrainedIn] < 1 {
		e := rule("requirements_not_met", "requires %s", u.TrainedIn)
		e.Details = map[string]any{"unmet": []pack.Requirement{{Type: "building", ID: u.TrainedIn, Level: 1}}}
		return nil, e
	}
	if un := c.unmet(ci, u.Requires); len(un) > 0 {
		e := rule("requirements_not_met", "requirements not met")
		e.Details = map[string]any{"unmet": un}
		return nil, e
	}
	jobs, err := c.openJobs(ci.ID, "train")
	if err != nil {
		return nil, err
	}
	if len(jobs) >= c.p.Params.TrainQueueMax {
		return nil, rule("queue_full", "training queue is full")
	}
	cost := rules.ScaleAmounts(u.Cost, qty)
	each := rules.DurationAt(pack.Duration{BaseSeconds: u.TrainSeconds, Growth: 1}, 1, c.cityMods(ci).TimeFactor("train_time"), c.profileSpeed(paramTrainSpeed))
	if err := c.spend(ci, cost, "train", fmt.Sprintf("%s:%d", u.ID, qty)); err != nil {
		return nil, err
	}
	return c.insertJob(ci, "train", u.ID, 0, qty, cost, queueEnd(c.now, jobs), each*qty)
}

// CancelJob cancels the LAST job of a queue (only the tail can be cancelled so
// other jobs' times stay valid) and refunds cancelRefundPct of its cost.
func (c *pctx) CancelJob(ci *City, jobID int64) (pack.Amounts, error) {
	var kind string
	var cityID, playerID int64
	var status string
	if err := c.tx.QueryRow(c.ctx, `SELECT kind, city_id, player_id, status FROM jobs WHERE id=$1 FOR UPDATE`, jobID).Scan(&kind, &cityID, &playerID, &status); err != nil {
		return nil, notFound("job")
	}
	if playerID != c.pl.ID || (kind != "research" && cityID != ci.ID) {
		return nil, notFound("job")
	}
	if status != "queued" {
		return nil, conflict("job_finished", "job is no longer queued")
	}
	jobs, err := c.openJobs(ci.ID, kind)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 || jobs[len(jobs)-1].ID != jobID {
		return nil, rule("not_last_in_queue", "only the last job of a queue can be cancelled")
	}
	return c.cancelQueuedJob(ci, jobs[len(jobs)-1])
}

// cancelQueuedJob cancels one queued job and gives back CancelRefundPct of its cost, pearls included.
func (c *pctx) cancelQueuedJob(ci *City, j Job) (pack.Amounts, error) {
	jobID := j.ID
	refund := pack.Amounts{}
	for r, n := range j.Cost {
		refund[r] = n * int64(c.p.Params.CancelRefundPct) / 100
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET status='cancelled' WHERE id=$1`, jobID); err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='job' AND ref_id=$1 AND status='pending'`, jobID); err != nil {
		return nil, err
	}
	target := c.city(j.CityID)
	if target == nil {
		target = ci
	}
	refundRes, refundPremium := c.splitPremium(refund)
	if err := c.refundPremium(refundPremium, fmt.Sprintf("job:%d:cancel", jobID)); err != nil {
		return nil, err
	}
	_, err := c.grant(target, refundRes, "cancel_refund", fmt.Sprintf("job:%d", jobID))
	return refund, err
}

// completeJob applies a finished job (event handler).
func (c *pctx) completeJob(jobID int64) error {
	var j Job
	var status string
	err := c.tx.QueryRow(c.ctx, `SELECT id, kind, item_id, level, quantity, city_id, status, cell_index, village, village_cell, repair, estate_tenure_id, estate_cell FROM jobs WHERE id=$1 FOR UPDATE`, jobID).
		Scan(&j.ID, &j.Kind, &j.Item, &j.Level, &j.Quantity, &j.CityID, &status, &j.CellIndex, &j.Village, &j.VillageCell, &j.Repair, &j.EstateTenureID, &j.EstateCell)
	if err != nil {
		return err
	}
	if status != "queued" {
		return nil // cancelled or already applied
	}
	ci := c.city(j.CityID)
	if ci == nil {
		gone, err := c.cityDeleted(j.CityID)
		if err != nil {
			return err
		}
		if !gone {
			return fmt.Errorf("job %d city %d not owned by player %d", j.ID, j.CityID, c.pl.ID)
		}
		if j.Kind != "research" { // build and train die with the city; research is player-wide (P-022)
			_, err := c.tx.Exec(c.ctx, `UPDATE jobs SET status='cancelled' WHERE id=$1`, j.ID)
			return err
		}
		ci = c.capital()
	}
	if j.Kind == "build" && j.EstateCell != nil {
		return c.completeEstateJob(ci, &j) // marks the job itself: the order may be cancelled instead
	}
	switch j.Kind {
	case "build":
		if j.Village != nil {
			if err := c.completeVillageJob(ci, &j); err != nil {
				return err
			}
		} else if j.cityBuild() && ci.Buildings[j.Item] < j.Level {
			if ci.Buildings[j.Item] == 0 && j.CellIndex != nil {
				c.rememberCell(ci.ID, j.Item, *j.CellIndex) // the mirror puts the new building on the chosen cell
			}
			ci.Buildings[j.Item] = j.Level
		}
	case "research":
		if t := c.p.Tech(j.Item); t != nil {
			c.clearOtherExclusive(t)
		}
		if c.pl.Techs[j.Item] < j.Level {
			c.pl.Techs[j.Item] = j.Level
		}
		c.recomputeMods()
	case "train":
		ci.Units[j.Item] += j.Quantity
		c.stat("units_trained", j.Quantity)
		c.stat("units_trained."+j.Item, j.Quantity)
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE jobs SET status='done' WHERE id=$1`, j.ID); err != nil {
		return err
	}
	return notify(c.ctx, c.tx, c.pl.ID, j.Kind+"_done", map[string]any{"item": j.Item, "level": j.Level, "quantity": j.Quantity, "cityId": ci.ID})
}

// Rename renames a city.
func (c *pctx) Rename(ci *City, name string) error {
	if !validName(name) {
		return invalid("name must be 3-24 letters, digits, spaces, _ . ' -")
	}
	ci.Name = name
	return nil
}
