package pack

import (
	"encoding/json"
	"strings"
	"testing"
)

// withMyLands extends the minimal pack with a valid My Lands section.
func withMyLands(t *testing.T) *Pack {
	t.Helper()
	p := loadMinimal(t)
	p.Races = append(p.Races, Race{ID: "knights", Name: LocText{"en": "Knights"}})
	p.Crystals = []CrystalType{{ID: "red", Tier: 1}, {ID: "green", Tier: 2}}
	p.BuildingTables = []BuildingTable{{
		Building: "hall",
		Levels: []BuildingLevel{
			{Level: 1, Cost: Amounts{"wood": 500}, TimeSeconds: 60, Effects: map[string]Num{"kills": {Base: 30}}},
			{Level: 2, Cost: Amounts{"wood": 1000, "gold": 5}, Crystals: Amounts{"red": 2}, Effects: map[string]Num{"capacity": {Base: 50, Races: map[string]float64{"knights": 100}}}},
		},
	}}
	p.ParamDefs = []ParamDef{{ID: "production", Min: 0.1, Max: 10, Default: 1}}
	p.ServerProfiles = []ServerProfile{{ID: "economic", Multipliers: map[string]float64{"production": 2}}}
	p.UnitDefs = []UnitDef{{
		ID: "carrier1", Category: "carriers", Level: 1,
		Params:    map[string]Num{"health": {Base: 10}, "upkeep": {Base: 1}},
		Cost:      Amounts{"gold": 5},
		Overrides: map[string]UnitOverride{"economic": {Params: map[string]Num{"upkeep": {Base: 0.5}}}},
	}}
	p.Services = []Service{{ID: "builders", Group: "speed", Proposed: true,
		Levels: []ServiceLevel{{Price: 10, DurationSeconds: 86400}}}}
	p.Params.PremiumResource = "gem"
	p.Params.CityLayout = &CityLayout{
		StartCells: 22, CapitalCells: 51, MaxByLevel: []int{22, 27, 33, 38, 43}, ExtraCities: 7,
		LevelBuilding: "hall", FieldLevelWeights: []int{20, 30, 25, 15, 10}, ExpandCost: map[string]int64{"gold": 25000},
		CellKinds: map[string]int{"gold": 1, "food": 1, "dead": 2}, CapitalCellKinds: map[string]int{"gold": 1, "dead": 4},
		DepositBuildings: map[string]string{"lumber": "gold"}, TerraformBuilding: "lumber",
	}
	p.Estates = []EstateDef{
		{ID: "quarry", Kind: "mine", Resource: "wood", PerHour: map[string][]int64{"wood": {264}}, Cells: []int{0},
			LifetimeDays: [2]int{15, 45}, Renewable: true, Tunnel: true, SiteWeight: 25, StartBuildings: map[string]int{"hall": 1}, BuildingCaps: map[string]int{"barracks": 7}},
		{ID: "pit", Kind: "pit", ResourcePool: []string{"wood", "gold"}, LevelWeights: []int{35, 25, 20, 12, 8},
			PerHour: map[string][]int64{"wood": {50, 100, 150, 200, 250}, "gold": {300, 600, 900, 1200, 1500}}, Cells: []int{6, 8, 10, 12, 14},
			LifetimeDays: [2]int{3, 60}, Renewable: true, Tunnel: true, SiteWeight: 35, AllowedBuildings: []string{"lumber"}},
		{ID: "grail", Kind: "grail", Resource: "gem", PerHour: map[string][]int64{"gem": {200}}, Cells: []int{4}, LifetimeDays: [2]int{1, 1}},
	}
	p.Params.Estates = &EstateParams{SiteChancePermille: 20, Renewal: EstateRenewal{Base: 200, Growth: 2, Days: 30},
		DefensiveBuildings: []string{"barracks"}, CaptureDamageLevels: 1}
	p.Params.Villages = &VillageParams{Count: 4, Cells: []string{"gold", "", ""}, Buildings: []string{"lumber"}, YieldBonusPct: 30, DecaySeconds: 691200, RepairPct: 50}
	p.Theme.RaceArt = map[string]map[string]map[string]string{
		"knights": {"hall": {"t1": "buildings/knight/City_hall_t1.webp", "build": "buildings/knight/City_hall_build.webp"}, "carrier1": {"default": "units/knight/carrier1.webp"}},
	}
	p.Geometry = &MapGeometry{EmpireWidth: 4, EmpireHeight: 4, KingdomWidth: 4, KingdomHeight: 4, Proposed: true} // the fixture map is 16 x 16
	return p
}

func TestMyLandsValid(t *testing.T) {
	l, err := Build(withMyLands(t))
	if err != nil {
		t.Fatal(err)
	}
	if l.Geometry.FieldsPerKingdom() != 16 {
		t.Fatal("fields per kingdom")
	}
}

func TestMyLandsErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(p *Pack)
		want   string
	}{
		{"table unknown building", func(p *Pack) { p.BuildingTables[0].Building = "nope" }, `unknown building "nope"`},
		{"level gap", func(p *Pack) { p.BuildingTables[0].Levels[1].Level = 3 }, "consecutive"},
		{"level >9", func(p *Pack) {
			p.BuildingTables[0].Levels = make([]BuildingLevel, 10)
			for i := range p.BuildingTables[0].Levels {
				p.BuildingTables[0].Levels[i].Level = i + 1
			}
		}, "at most 9"},
		{"cost unknown resource", func(p *Pack) { p.BuildingTables[0].Levels[0].Cost["mana"] = 1 }, `unknown resource "mana"`},
		{"negative cost", func(p *Pack) { p.BuildingTables[0].Levels[0].Cost["wood"] = -1 }, "negative"},
		{"unknown crystal", func(p *Pack) { p.BuildingTables[0].Levels[1].Crystals["blue"] = 1 }, `unknown crystal "blue"`},
		{"crystal tier", func(p *Pack) { p.Crystals[0].Tier = 0 }, "tier"},
		{"override unknown race", func(p *Pack) {
			p.BuildingTables[0].Levels[1].Effects["capacity"] = Num{Base: 50, Races: map[string]float64{"orcs": 1}}
		}, `unknown race "orcs"`},
		{"param range", func(p *Pack) { p.ServerProfiles[0].Multipliers["production"] = 99 }, "out of range"},
		{"unknown multiplier", func(p *Pack) { p.ServerProfiles[0].Multipliers["luck"] = 1 }, `unknown param "luck"`},
		{"paramdef bounds", func(p *Pack) { p.ParamDefs[0].Min = 20 }, "min"},
		{"unit level", func(p *Pack) { p.UnitDefs[0].Level = 5 }, "level"},
		{"unit override profile", func(p *Pack) {
			p.UnitDefs[0].Overrides = map[string]UnitOverride{"ghost": {}}
		}, `unknown server profile "ghost"`},
		{"service no levels", func(p *Pack) { p.Services[0].Levels = nil }, "levels"},
		{"service price", func(p *Pack) { p.Services[0].Levels[0].Price = 0 }, "price"},
		{"service needs premium", func(p *Pack) { p.Params.PremiumResource = "" }, "premiumResource"},
		{"geometry", func(p *Pack) { p.Geometry.KingdomWidth = 0 }, "kingdomWidth"},
		{"geometry vs map", func(p *Pack) { p.Geometry.EmpireWidth = 5 }, "need mapWidth=20"},
		{"dup id", func(p *Pack) { p.Services[0].ID = "red" }, "duplicate id"},
		{"level building unknown", func(p *Pack) { p.Params.CityLayout.LevelBuilding = "nope" }, `levelBuilding: unknown building "nope"`},
		{"level building too low", func(p *Pack) { p.Buildings[0].MaxLevel = 3 }, "maxLevel"},
		{"field weights length", func(p *Pack) { p.Params.CityLayout.FieldLevelWeights = []int{1, 2} }, "fieldLevelWeights"},
		{"field weights negative", func(p *Pack) { p.Params.CityLayout.FieldLevelWeights = []int{-1, 1, 1, 1, 1} }, "fieldLevelWeights"},
		{"expand cost unknown resource", func(p *Pack) { p.Params.CityLayout.ExpandCost = map[string]int64{"mana": 1} }, `expandCost: unknown resource "mana"`},
		{"expand cost not positive", func(p *Pack) { p.Params.CityLayout.ExpandCost = map[string]int64{"gold": 0} }, "expandCost"},
		{"race art unknown race", func(p *Pack) { p.Theme.RaceArt["orcs"] = p.Theme.RaceArt["knights"] }, `theme.raceArt: unknown race "orcs"`},
		{"race art unknown entity", func(p *Pack) { p.Theme.RaceArt["knights"]["nope"] = map[string]string{"t1": "buildings/x.webp"} }, `theme.raceArt.knights: unknown building or unit "nope"`},
		{"race art svg", func(p *Pack) { p.Theme.RaceArt["knights"]["hall"]["t1"] = "buildings/knight/hall.svg" }, "raster"},
		{"race art absolute", func(p *Pack) { p.Theme.RaceArt["knights"]["hall"]["t1"] = "/etc/hall.webp" }, "relative"},
		{"race art traversal", func(p *Pack) { p.Theme.RaceArt["knights"]["hall"]["t1"] = "../hall.webp" }, "relative"},
		{"race art empty stage", func(p *Pack) { p.Theme.RaceArt["knights"]["hall"][""] = "buildings/a.webp" }, "stage"},
		{"terraform building unknown", func(p *Pack) { p.Params.CityLayout.TerraformBuilding = "nope" }, `terraformBuilding: unknown building "nope"`},
		{"cell kinds unknown", func(p *Pack) { p.Params.CityLayout.CellKinds["mana"] = 1 }, `cellKinds: unknown kind "mana"`},
		{"cell kinds negative", func(p *Pack) { p.Params.CityLayout.CellKinds["dead"] = -1 }, "cellKinds"},
		{"cell kinds too many", func(p *Pack) { p.Params.CityLayout.CellKinds["dead"] = 30 }, "cellKinds"},
		{"capital kinds too many", func(p *Pack) { p.Params.CityLayout.CapitalCellKinds["dead"] = 60 }, "capitalCellKinds"},
		{"deposit building unknown", func(p *Pack) { p.Params.CityLayout.DepositBuildings["nope"] = "gold" }, `depositBuildings: unknown building "nope"`},
		{"deposit resource unknown", func(p *Pack) { p.Params.CityLayout.DepositBuildings["lumber"] = "mana" }, `depositBuildings: unknown resource "mana"`},
		{"deposit free tech unknown", func(p *Pack) { p.Params.CityLayout.DepositFreeTech = "nope" }, `depositFreeTech: unknown tech "nope"`},
		{"estate dup id", func(p *Pack) { p.Estates[1].ID = "quarry" }, "duplicate id"},
		{"estate kind", func(p *Pack) { p.Estates[0].Kind = "castle" }, "kind"},
		{"estate no resource", func(p *Pack) { p.Estates[0].Resource = "" }, "resource"},
		{"estate unknown resource", func(p *Pack) { p.Estates[0].Resource = "mana" }, `unknown resource "mana"`},
		{"estate perHour levels", func(p *Pack) { p.Estates[1].PerHour["wood"] = []int64{1} }, "perHour"},
		{"estate perHour missing resource", func(p *Pack) { delete(p.Estates[1].PerHour, "gold") }, "perHour"},
		{"estate cells levels", func(p *Pack) { p.Estates[1].Cells = []int{1} }, "cells"},
		{"estate lifetime", func(p *Pack) { p.Estates[0].LifetimeDays = [2]int{10, 5} }, "lifetimeDays"},
		{"estate start building", func(p *Pack) { p.Estates[0].StartBuildings["nope"] = 1 }, `unknown building "nope"`},
		{"estate site weight", func(p *Pack) { p.Estates[0].SiteWeight = -1 }, "siteWeight"},
		{"village count", func(p *Pack) { p.Params.Villages.Count = 0 }, "villages.count"},
		{"village no cells", func(p *Pack) { p.Params.Villages.Cells = nil }, "villages.cells"},
		{"village unknown deposit", func(p *Pack) { p.Params.Villages.Cells = []string{"mana"} }, `unknown deposit "mana"`},
		{"village no buildings", func(p *Pack) { p.Params.Villages.Buildings = nil }, "villages.buildings"},
		{"village unknown building", func(p *Pack) { p.Params.Villages.Buildings = []string{"nope"} }, `unknown building "nope"`},
		{"village deposit missing", func(p *Pack) { p.Params.Villages.Cells = []string{"", ""} }, "has none"},
		{"village tech", func(p *Pack) { p.Params.Villages.RequiresTech = "nope" }, `unknown tech "nope"`},
		{"village bonus", func(p *Pack) { p.Params.Villages.YieldBonusPct = -1 }, "yieldBonusPct"},
		{"village decay", func(p *Pack) { p.Params.Villages.DecaySeconds = 0 }, "decaySeconds"},
		{"village repair", func(p *Pack) { p.Params.Villages.RepairPct = 0 }, "repairPct"},
		{"estate cap above max level", func(p *Pack) { p.Estates[0].BuildingCaps["barracks"] = 99 }, "buildingCaps"},
		{"estate cap zero", func(p *Pack) { p.Estates[0].BuildingCaps["barracks"] = 0 }, "buildingCaps"},
		{"estate start above cap", func(p *Pack) { p.Estates[0].BuildingCaps["hall"] = 1; p.Estates[0].StartBuildings["hall"] = 2 }, "startBuildings"},
		{"estate start level zero", func(p *Pack) { p.Estates[0].StartBuildings["hall"] = 0 }, "startBuildings"},
		{"estate allows a defensive building", func(p *Pack) { p.Estates[1].AllowedBuildings = []string{"barracks"} }, "defensive"},
		{"estate params chance", func(p *Pack) { p.Params.Estates.SiteChancePermille = 2000 }, "siteChancePermille"},
		{"estate params renewal", func(p *Pack) { p.Params.Estates.Renewal.Growth = 0.5 }, "renewal"},
		{"estate params defensive", func(p *Pack) { p.Params.Estates.DefensiveBuildings = []string{"nope"} }, `unknown building "nope"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := withMyLands(t)
			c.mutate(p)
			expectErr(t, p, c.want)
		})
	}
}

func TestNumJSON(t *testing.T) {
	var m map[string]Num
	if err := json.Unmarshal([]byte(`{"a":5,"b":{"base":50,"races":{"knights":100}}}`), &m); err != nil {
		t.Fatal(err)
	}
	if m["a"].Base != 5 || m["b"].For("knights") != 100 || m["b"].For("other") != 50 {
		t.Fatalf("bad decode %+v", m)
	}
	out, _ := json.Marshal(m)
	if !strings.Contains(string(out), `"a":5`) {
		t.Fatalf("plain number must stay a number: %s", out)
	}
	if err := json.Unmarshal([]byte(`{"b":{"base":1,"evil":2}}`), &m); err == nil {
		t.Fatal("unknown field in Num must be rejected")
	}
}

func TestMyLandsUnknownFieldRejected(t *testing.T) {
	_, err := Parse([]byte(`{"formatVersion":1,"geometry":{"empireWidth":1,"bogus":2}}`))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got %v", err)
	}
}

// Removing a crystal id used by an older version needs a migrations entry.
func TestMyLandsMigrationTargets(t *testing.T) {
	p := withMyLands(t)
	p.Migrations = []Migration{{FromVersion: "0.9.0", Renames: map[string]string{"old_service": "builders"}}}
	if errs := Validate(p); errs != nil {
		t.Fatalf("rename to new id must validate: %v", errs)
	}
	p.Migrations[0].Renames["old_crystal"] = "gone"
	expectErr(t, p, "targets unknown id")
}

func TestSamplePackTables(t *testing.T) {
	l, err := LoadFile("../../../packs/mylands-sample")
	if err != nil {
		t.Fatal(err)
	}
	var fort, hall BuildingTable
	for _, tb := range l.BuildingTables {
		switch tb.Building {
		case "fortification":
			fort = tb
		case "hall":
			hall = tb
		}
	}
	if len(fort.Levels) != 9 || fort.Levels[8].Effects["kills"].Base != 1000 || fort.Levels[8].Cost["gold"] != 5000000 {
		t.Fatalf("fortification level 9 mismatch: %+v", fort.Levels)
	}
	if _, ok := fort.Levels[0].Cost["pearl"]; ok {
		t.Fatal("zero source cost must stay absent")
	}
	if c := hall.Levels[0].Effects["carrierCapacity"]; c.For("human") != 50 || c.For("knights") != 100 {
		t.Fatalf("race override: %+v", c)
	}
}

// Additive schema: per-profile building overrides, unit names, table-backed buildings.
func TestMyLandsBuildingOverridesAndNames(t *testing.T) {
	p := withMyLands(t)
	p.BuildingTables[0].Levels[0].Overrides = map[string]map[string]Num{"economic": {"kills": {Base: 60}}}
	if errs := Validate(p); errs != nil {
		t.Fatalf("valid overrides rejected: %v", errs)
	}
	p.BuildingTables[0].Levels[0].Overrides = map[string]map[string]Num{"ghost": {"kills": {Base: 1}}}
	expectErr(t, p, `unknown server profile "ghost"`)
	p = withMyLands(t)
	p.BuildingTables[0].Levels[0].Overrides = map[string]map[string]Num{"economic": {"Bad_Name": {Base: 1}}}
	expectErr(t, p, "parameter name")
	p = withMyLands(t)
	p.UnitDefs[0].Names = map[string]LocText{"knights": {"en": "Page"}, NeutralNames: {"en": "Rat"}}
	if errs := Validate(p); errs != nil {
		t.Fatalf("valid names rejected: %v", errs)
	}
	p.UnitDefs[0].Names["orcs"] = LocText{"en": "x"}
	expectErr(t, p, `names: unknown race "orcs"`)
	p = withMyLands(t)
	p.UnitDefs[0].Names = map[string]LocText{"knights": {"de": "x"}}
	expectErr(t, p, "undeclared locale")
}

func TestTableBackedBuildingMayOmitLegacyCost(t *testing.T) {
	p := withMyLands(t)
	p.Buildings[0].Cost = Cost{}
	p.Buildings[0].Time = Duration{}
	if errs := Validate(p); errs != nil { // building "hall" has a table
		t.Fatalf("table-backed building must not need legacy cost: %v", errs)
	}
	p.BuildingTables = nil
	expectErr(t, p, "cost")
}
