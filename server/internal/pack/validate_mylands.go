package pack

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
)

const (
	maxBuildingLevel = 9
	maxUnitLevel     = 4
)

// Parameter names inside level tables and unit tables are camelCase.
var reParamName = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,47}$`)

func (v *validator) collectMyLandsIDs() {
	for _, x := range v.p.Crystals {
		v.addID("crystal", x.ID)
	}
	for _, x := range v.p.ParamDefs {
		v.addID("paramDef", x.ID)
	}
	for _, x := range v.p.ServerProfiles {
		v.addID("serverProfile", x.ID)
	}
	for _, x := range v.p.UnitDefs {
		v.addID("unitDef", x.ID)
	}
	for _, x := range v.p.Services {
		v.addID("service", x.ID)
	}
}

func sortedKeys[T any](m map[string]T) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func (v *validator) kindAmounts(where string, a Amounts, kind string) {
	for _, k := range sortedKeys(a) {
		if !v.is(kind, k) {
			v.errf("%s: unknown %s %q", where, kind, k)
		}
		if a[k] < 0 {
			v.errf("%s: %q is negative", where, k)
		}
	}
}

func (v *validator) nums(where string, m map[string]Num) {
	for _, k := range sortedKeys(m) {
		if !reParamName.MatchString(k) {
			v.errf("%s: parameter name %q invalid", where, k)
		}
		for _, r := range sortedKeys(m[k].Races) {
			if !v.is("race", r) {
				v.errf("%s.%s: unknown race %q", where, k, r)
			}
		}
	}
}

func (v *validator) cityLayout() {
	l := v.p.Params.CityLayout
	if l == nil {
		return
	}
	if l.StartCells < 1 || l.CapitalCells < l.StartCells || l.ExtraCities < 0 || len(l.MaxByLevel) == 0 {
		v.errf("params.cityLayout: need startCells >= 1, capitalCells >= startCells, extraCities >= 0 and maxByLevel")
		return
	}
	for i, m := range l.MaxByLevel {
		if m < l.StartCells || (i > 0 && m < l.MaxByLevel[i-1]) {
			v.errf("params.cityLayout.maxByLevel[%d]=%d must be ascending and >= startCells", i, m)
		}
	}
	if l.LevelBuilding != "" {
		if !v.is("building", l.LevelBuilding) {
			v.errf("params.cityLayout.levelBuilding: unknown building %q", l.LevelBuilding)
		} else if b := v.buildingMaxLevel(l.LevelBuilding); b < len(l.MaxByLevel) {
			v.errf("params.cityLayout.levelBuilding %q: maxLevel %d is below the %d city levels", l.LevelBuilding, b, len(l.MaxByLevel))
		}
	}
	if len(l.FieldLevelWeights) > 0 {
		sum := 0
		for _, w := range l.FieldLevelWeights {
			if w < 0 {
				sum = -1 << 30
			}
			sum += w
		}
		if len(l.FieldLevelWeights) != len(l.MaxByLevel) || sum <= 0 {
			v.errf("params.cityLayout.fieldLevelWeights: need %d non-negative weights with a positive sum", len(l.MaxByLevel))
		}
	}
	v.cellKinds("cellKinds", l.CellKinds, l.StartCells)
	v.cellKinds("capitalCellKinds", l.CapitalCellKinds, l.CapitalCells)
	for _, b := range sortedKeys(l.DepositBuildings) {
		if !v.is("building", b) {
			v.errf("params.cityLayout.depositBuildings: unknown building %q", b)
		}
		if r := l.DepositBuildings[b]; !v.isResource(r) {
			v.errf("params.cityLayout.depositBuildings: unknown resource %q", r)
		}
	}
	if l.TerraformBuilding != "" && !v.is("building", l.TerraformBuilding) {
		v.errf("params.cityLayout.terraformBuilding: unknown building %q", l.TerraformBuilding)
	}
	if l.DepositFreeTech != "" && !v.is("tech", l.DepositFreeTech) {
		v.errf("params.cityLayout.depositFreeTech: unknown tech %q", l.DepositFreeTech)
	}
	for _, r := range sortedKeys(l.ExpandCost) {
		if !v.isResource(r) {
			v.errf("params.cityLayout.expandCost: unknown resource %q", r)
		} else if l.ExpandCost[r] <= 0 {
			v.errf("params.cityLayout.expandCost.%s: must be positive", r)
		}
	}
}

// cellKinds checks quotas of deposit and dead cells: known kinds, no negative number, total within the cells.
func (v *validator) cellKinds(name string, kinds map[string]int, cells int) {
	total := 0
	for _, k := range sortedKeys(kinds) {
		if k != "dead" && !v.isResource(k) {
			v.errf("params.cityLayout.%s: unknown kind %q", name, k)
		}
		if kinds[k] < 0 {
			v.errf("params.cityLayout.%s.%s: must not be negative", name, k)
		}
		total += kinds[k]
	}
	if total > cells {
		v.errf("params.cityLayout.%s: %d special cells do not fit into %d cells", name, total, cells)
	}
}

func (v *validator) buildingMaxLevel(id string) int {
	for _, b := range v.p.Buildings {
		if b.ID == id {
			return b.MaxLevel
		}
	}
	return 0
}

func (v *validator) myLands() {
	p := v.p
	v.cityLayout()
	v.estates()
	v.villages()
	for i, c := range p.Crystals {
		if c.Tier < 1 {
			v.errf("crystals[%d](%s): tier must be >= 1", i, c.ID)
		}
	}
	seenTable := map[string]bool{}
	for i, t := range p.BuildingTables {
		w := fmt.Sprintf("buildingTables[%d](%s)", i, t.Building)
		if !v.is("building", t.Building) {
			v.errf("%s: unknown building %q", w, t.Building)
		}
		if seenTable[t.Building] {
			v.errf("%s: duplicate table for building", w)
		}
		seenTable[t.Building] = true
		if len(t.Levels) > maxBuildingLevel {
			v.errf("%s: at most %d levels", w, maxBuildingLevel)
		}
		for j, l := range t.Levels {
			lw := fmt.Sprintf("%s.levels[%d]", w, j)
			if l.Level != j+1 {
				v.errf("%s: levels must be consecutive from 1 (got %d)", lw, l.Level)
			}
			v.kindAmounts(lw+".cost", l.Cost, "resource")
			v.kindAmounts(lw+".crystals", l.Crystals, "crystal")
			if l.TimeSeconds < 0 {
				v.errf("%s: timeSeconds is negative", lw)
			}
			v.nums(lw+".effects", l.Effects)
			for _, prof := range sortedKeys(l.Overrides) {
				if !v.is("serverProfile", prof) {
					v.errf("%s.overrides: unknown server profile %q", lw, prof)
				}
				v.nums(lw+".overrides."+prof, l.Overrides[prof])
			}
		}
	}
	defs := map[string]ParamDef{}
	for i, d := range p.ParamDefs {
		w := fmt.Sprintf("paramDefs[%d](%s)", i, d.ID)
		if d.Min > d.Max {
			v.errf("%s: min %v > max %v", w, d.Min, d.Max)
		}
		if d.Default < d.Min || d.Default > d.Max {
			v.errf("%s: default %v out of range [%v, %v]", w, d.Default, d.Min, d.Max)
		}
		defs[d.ID] = d
	}
	defaults := 0
	for i, s := range p.ServerProfiles {
		w := fmt.Sprintf("serverProfiles[%d](%s)", i, s.ID)
		if len(s.Name) > 0 {
			v.text(w+".name", s.Name, false)
		}
		if len(s.Desc) > 0 {
			v.text(w+".desc", s.Desc, false)
		}
		if s.Default {
			defaults++
			if !s.Proposed {
				v.errf("%s: default profile must be proposed", w)
			}
		}
		for _, k := range sortedKeys(s.Multipliers) {
			d, ok := defs[k]
			if !ok {
				v.errf("%s: unknown param %q", w, k)
				continue
			}
			if x := s.Multipliers[k]; x < d.Min || x > d.Max {
				v.errf("%s.%s=%v out of range [%v, %v]", w, k, x, d.Min, d.Max)
			}
		}
	}
	if defaults > 1 {
		v.errf("serverProfiles: at most one default profile, got %d", defaults)
	}
	for i, u := range p.UnitDefs {
		w := fmt.Sprintf("unitDefs[%d](%s)", i, u.ID)
		if !reEntityID.MatchString(u.Category) {
			v.errf("%s: category %q invalid", w, u.Category)
		}
		if u.Level < 1 || u.Level > maxUnitLevel {
			v.errf("%s: level %d out of range [1, %d]", w, u.Level, maxUnitLevel)
		}
		v.nums(w+".params", u.Params)
		for _, k := range sortedKeys(u.Names) {
			if k != NeutralNames && !v.is("race", k) {
				v.errf("%s.names: unknown race %q", w, k)
			}
			v.text(w+".names."+k, u.Names[k], false)
		}
		v.kindAmounts(w+".cost", u.Cost, "resource")
		for _, prof := range sortedKeys(u.Overrides) {
			ow := w + ".overrides." + prof
			if !v.is("serverProfile", prof) {
				v.errf("%s: unknown server profile %q", ow, prof)
			}
			v.nums(ow+".params", u.Overrides[prof].Params)
			v.kindAmounts(ow+".cost", u.Overrides[prof].Cost, "resource")
		}
	}
	for i, s := range p.Services {
		w := fmt.Sprintf("services[%d](%s)", i, s.ID)
		if !reEntityID.MatchString(s.Group) {
			v.errf("%s: group %q invalid", w, s.Group)
		}
		if len(s.Levels) == 0 {
			v.errf("%s: levels must not be empty", w)
		}
		if len(s.Name) > 0 {
			v.text(w+".name", s.Name, false)
		}
		v.nums(w+".params", s.Params)
		if s.Renewal != "" && s.Renewal != RenewalUpgradeReplaces {
			v.errf("%s: renewal %q invalid", w, s.Renewal)
		}
		var prev int64
		for j, l := range s.Levels {
			lw := fmt.Sprintf("%s.levels[%d]", w, j)
			if l.PriceUnknown && l.Price != 0 {
				v.errf("%s: priceUnknown excludes price", lw)
			} else if !l.PriceUnknown && l.Price < 1 {
				v.errf("%s: price must be >= 1", lw)
			}
			if l.DurationUnknown && l.DurationSeconds != 0 {
				v.errf("%s: durationUnknown excludes durationSeconds", lw)
			} else if !l.DurationUnknown && l.DurationSeconds < 1 {
				v.errf("%s: durationSeconds must be >= 1", lw)
			}
			if l.CooldownMonths < 0 {
				v.errf("%s: cooldownMonths is negative", lw)
			}
			if s.Renewal != "" && l.DurationSeconds > 0 {
				if l.DurationSeconds <= prev {
					v.errf("%s: levels must run from weaker to stronger (durationSeconds must grow)", lw)
				}
				prev = l.DurationSeconds
			}
		}
		if !v.is("resource", p.Params.PremiumResource) {
			v.errf("%s: params.premiumResource must name a resource", w)
		}
	}
	if g := p.Geometry; g != nil {
		for _, f := range []struct {
			n string
			x int
		}{{"empireWidth", g.EmpireWidth}, {"empireHeight", g.EmpireHeight}, {"kingdomWidth", g.KingdomWidth}, {"kingdomHeight", g.KingdomHeight}} {
			if f.x < 1 {
				v.errf("geometry.%s must be a positive integer", f.n)
			}
		}
		// The map is the empire cut into kingdoms: every kingdom is a block of fields (customer reference, P-077, P-078).
		if g.EmpireWidth*g.KingdomWidth != p.Params.MapWidth || g.EmpireHeight*g.KingdomHeight != p.Params.MapHeight {
			v.errf("geometry: empire %dx%d kingdoms of %dx%d fields need mapWidth=%d mapHeight=%d, the pack has %dx%d",
				g.EmpireWidth, g.EmpireHeight, g.KingdomWidth, g.KingdomHeight, g.EmpireWidth*g.KingdomWidth, g.EmpireHeight*g.KingdomHeight, p.Params.MapWidth, p.Params.MapHeight)
		}
	}
}

func (v *validator) estates() {
	p := v.p
	if e := p.Params.Estates; e != nil {
		if e.SiteChancePermille < 0 || e.SiteChancePermille > 1000 {
			v.errf("params.estates.siteChancePermille=%d must be 0..1000", e.SiteChancePermille)
		}
		if e.Renewal.Base <= 0 || e.Renewal.Growth < 1 || e.Renewal.Days <= 0 {
			v.errf("params.estates.renewal: need base > 0, growth >= 1 and days > 0")
		}
		if e.CaptureDamageLevels < 0 {
			v.errf("params.estates.captureDamageLevels must be >= 0")
		}
		for _, b := range e.DefensiveBuildings {
			if !v.is("building", b) {
				v.errf("params.estates.defensiveBuildings: unknown building %q", b)
			}
		}
	}
	seen := map[string]bool{}
	for i, d := range p.Estates {
		w := fmt.Sprintf("estates[%d](%s)", i, d.ID)
		if seen[d.ID] {
			v.errf("%s: duplicate id", w)
		}
		seen[d.ID] = true
		if !EstateKinds[d.Kind] {
			v.errf("%s: kind %q must be one of mine, pit, lake, grail", w, d.Kind)
		}
		if d.Resource == "" && len(d.ResourcePool) == 0 {
			v.errf("%s: need a resource or a resourcePool", w)
		}
		produced := append([]string{}, d.ResourcePool...)
		if d.Resource != "" {
			produced = append(produced, d.Resource)
		}
		levels := d.Levels()
		for _, r := range produced {
			if !v.isResource(r) {
				v.errf("%s: unknown resource %q", w, r)
			} else if len(d.PerHour[r]) != levels {
				v.errf("%s: perHour.%s needs %d level values", w, r, levels)
			}
		}
		for _, wt := range d.LevelWeights {
			if wt < 0 {
				v.errf("%s: levelWeights must not be negative", w)
			}
		}
		if len(d.Cells) != levels {
			v.errf("%s: cells needs %d level values", w, levels)
		}
		for _, c := range d.Cells {
			if c < 0 {
				v.errf("%s: cells must not be negative", w)
			}
		}
		if d.LifetimeDays[0] < 1 || d.LifetimeDays[1] < d.LifetimeDays[0] {
			v.errf("%s: lifetimeDays must be [min, max] with 1 <= min <= max", w)
		}
		if d.SiteWeight < 0 {
			v.errf("%s: siteWeight must not be negative", w)
		}
		for _, b := range sortedKeys(d.StartBuildings) {
			if !v.is("building", b) {
				v.errf("%s: startBuildings: unknown building %q", w, b)
			} else if l := d.StartBuildings[b]; l < 1 || l > v.estateCap(d, b) {
				v.errf("%s: startBuildings.%s=%d must be 1..%d (the cap of the estate)", w, b, l, v.estateCap(d, b))
			}
		}
		for _, b := range sortedKeys(d.BuildingCaps) {
			if !v.is("building", b) {
				v.errf("%s: buildingCaps: unknown building %q", w, b)
			} else if c := d.BuildingCaps[b]; c < 1 || c > v.maxLevelOf(b) {
				v.errf("%s: buildingCaps.%s=%d must be 1..%d (the building maximum)", w, b, c, v.maxLevelOf(b))
			}
		}
		for _, b := range d.AllowedBuildings {
			if !v.is("building", b) {
				v.errf("%s: allowedBuildings: unknown building %q", w, b)
			} else if v.p.Params.Estates != nil && slices.Contains(v.p.Params.Estates.DefensiveBuildings, b) {
				v.errf("%s: allowedBuildings: %q is a defensive building; estates get none in this version (P-044)", w, b)
			}
		}
	}
}

// maxLevelOf is the maximum level of a building of the pack, 0 when it does not exist.
func (v *validator) maxLevelOf(id string) int {
	for i := range v.p.Buildings {
		if v.p.Buildings[i].ID == id {
			return v.p.Buildings[i].MaxLevel
		}
	}
	return 0
}

// estateCap is the highest level a building may reach on an estate: its cap, else the building maximum.
func (v *validator) estateCap(d EstateDef, id string) int {
	if c, ok := d.BuildingCaps[id]; ok && c >= 1 {
		return min(c, v.maxLevelOf(id))
	}
	return v.maxLevelOf(id)
}

func (v *validator) villages() {
	vp := v.p.Params.Villages
	if vp == nil {
		return
	}
	if vp.Count < 1 || vp.Count > 8 {
		v.errf("params.villages.count=%d must be 1..8", vp.Count)
	}
	if len(vp.Cells) < 1 {
		v.errf("params.villages.cells must not be empty")
	}
	for _, c := range vp.Cells {
		if c != "" && !v.isResource(c) {
			v.errf("params.villages.cells: unknown deposit %q", c)
		}
	}
	if len(vp.Buildings) == 0 {
		v.errf("params.villages.buildings must not be empty")
	}
	for _, b := range vp.Buildings {
		if !v.is("building", b) {
			v.errf("params.villages.buildings: unknown building %q", b)
			continue
		}
		if dep := v.p.Params.CityLayout.DepositBuildings[b]; dep != "" && !slices.Contains(vp.Cells, dep) {
			v.errf("params.villages.buildings: %q needs a %q cell, the village has none", b, dep)
		}
	}
	if vp.RequiresTech != "" && !v.is("tech", vp.RequiresTech) {
		v.errf("params.villages.requiresTech: unknown tech %q", vp.RequiresTech)
	}
	if vp.YieldBonusPct < 0 {
		v.errf("params.villages.yieldBonusPct must be >= 0")
	}
	if vp.DecaySeconds <= 0 {
		v.errf("params.villages.decaySeconds must be > 0")
	}
	if vp.RepairPct < 1 || vp.RepairPct > 100 {
		v.errf("params.villages.repairPct=%d must be 1..100", vp.RepairPct)
	}
}
