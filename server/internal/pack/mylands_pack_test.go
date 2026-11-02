package pack

import (
	"math"
	"os"
	"strings"
	"testing"
)

const myLandsPackDir = "../../../packs/mylands"

func loadMyLands(t *testing.T) *Loaded {
	t.Helper()
	l, err := LoadFile(myLandsPackDir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func tableOf(t *testing.T, l *Loaded, id string) BuildingTable {
	t.Helper()
	for _, tb := range l.BuildingTables {
		if tb.Building == id {
			return tb
		}
	}
	t.Fatalf("no building table %q", id)
	return BuildingTable{}
}

// ML-D02: eight races, two factions, no invented percentages.
func TestMyLandsPackRaces(t *testing.T) {
	l := loadMyLands(t)
	if len(l.Races) != 8 {
		t.Fatalf("races = %d, want 8", len(l.Races))
	}
	want := map[string]string{"knights": "Рыцари", "elves": "Эльфы", "wizards": "Волшебники", "elementals": "Элементали",
		"demons": "Демоны", "dark_elves": "Тёмные Эльфы", "undead": "Нежить", "chimeras": "Химеры"}
	light := 0
	for _, r := range l.Races {
		if want[r.ID] != r.Name["ru"] {
			t.Errorf("race %s name %q", r.ID, r.Name["ru"])
		}
		if len(r.Modifiers) != 0 {
			t.Errorf("race %s has invented modifiers", r.ID)
		}
		if r.Faction == "light" {
			light++
		}
	}
	if light != 4 {
		t.Errorf("light faction races = %d, want 4", light)
	}
}

func TestMyLandsPackResourcesAndCrystals(t *testing.T) {
	l := loadMyLands(t)
	for _, id := range []string{"gold", "wood", "stone", "iron", "grain", "pearl"} {
		if l.resources[id] == nil {
			t.Errorf("missing resource %s", id)
		}
	}
	if l.Params.PremiumResource != "pearl" || l.resources["pearl"].Kind != "premium" {
		t.Error("pearl must be the premium resource")
	}
	if len(l.Crystals) != 10 {
		t.Fatalf("crystals = %d, want 10", len(l.Crystals))
	}
	tiers := map[int]int{}
	for _, c := range l.Crystals {
		tiers[c.Tier]++
	}
	if tiers[1] != 5 || tiers[2] != 5 {
		t.Errorf("crystal tiers %v", tiers)
	}
	if g := l.Geometry; g == nil || g.EmpireWidth != 73 || g.EmpireHeight != 22 || g.FieldsPerKingdom() != 63 || l.Params.MapWidth != 73*9 || l.Params.MapHeight != 22*7 {
		t.Errorf("geometry %+v", g)
	}
}

// ML-D03: every table-backed building has the documented level count.
func TestMyLandsPackBuildings(t *testing.T) {
	l := loadMyLands(t)
	levels := map[string]int{"tavern": 3, "terraformer": 2, "recovery": 2, "colony": 1, "city_hall": 5}
	std9 := []string{"houses", "warehouse", "market", "shop", "windmill", "samwill", "mine_gold", "mine_iron", "mine_stone",
		"alchemist", "prison", "artefact_store", "temple", "resurrector", "exped", "fortification", "tower", "magic_tower",
		"watch_tower", "antiwatch_tower", "spy_guild", "antispy_guild", "merch_guild", "clan_warehouse", "clan_reservation",
		"scavenger_build", "melee_build", "cavalry_build", "flyer_build", "range_build", "healer_build", "miner_build", "mage_build"}
	for _, id := range std9 {
		levels[id] = 9
	}
	for _, id := range []string{"warehouse_kz", "houses_kz", "fortification_kz", "tower_kz", "magic_tower_kz", "resurrector_kz",
		"antiwatch_tower_kz", "antispy_guild_kz", "merch_guild_kz", "scavenger_build_kz", "melee_build_kz", "cavalry_build_kz",
		"flyer_build_kz", "range_build_kz", "healer_build_kz", "miner_build_kz", "mage_build_kz"} {
		levels[id] = 7
	}
	for id, n := range levels {
		if l.buildings[id] == nil {
			t.Errorf("building %s missing", id)
			continue
		}
		if got := len(tableOf(t, l, id).Levels); got != n {
			t.Errorf("%s levels = %d, want %d", id, got, n)
		}
		if l.buildings[id].MaxLevel != n {
			t.Errorf("%s maxLevel = %d, want %d", id, l.buildings[id].MaxLevel, n)
		}
	}
	if len(l.Buildings) != len(levels) || len(l.BuildingTables) != len(levels) {
		t.Errorf("buildings %d tables %d, want %d", len(l.Buildings), len(l.BuildingTables), len(levels))
	}
}

func TestMyLandsPackBuildingValues(t *testing.T) {
	l := loadMyLands(t)
	fort := tableOf(t, l, "fortification").Levels[8]
	if fort.Effects["kills"].Base != 1000 {
		t.Errorf("fortification L9 kills = %v", fort.Effects["kills"])
	}
	if fort.Cost["gold"] != 5000000 || fort.Cost["iron"] != 2500000 {
		t.Errorf("fortification L9 cost %v", fort.Cost)
	}
	// INFERRED crystals: one unit per icon (Alchemy page): emerald, white, amethyst x2.
	if fort.Crystals["emerald"] != 1 || fort.Crystals["white"] != 1 || fort.Crystals["amethyst"] != 2 {
		t.Errorf("fortification L9 crystals %v", fort.Crystals)
	}
	if got := tableOf(t, l, "temple").Levels[8].Effects["mercyLimit"].Base; got != 750 {
		t.Errorf("temple L9 mercyLimit = %v", got)
	}
	if got := tableOf(t, l, "exped").Levels[8].Effects["explorerCount"].Base; got != 15 {
		t.Errorf("exped L9 explorerCount = %v", got)
	}
	// blank source cell stays absent (Houses L1 needs only wood).
	h1 := tableOf(t, l, "houses").Levels[0]
	if _, ok := h1.Cost["gold"]; ok || h1.Cost["wood"] != 500 {
		t.Errorf("houses L1 cost %v", h1.Cost)
	}
	// race override, plus per-profile override with race on top (Windmill L2).
	w := tableOf(t, l, "windmill").Levels[1]
	if e := w.Effects["grainPerHour"]; e.Base != 12 || e.For("knights") != 18 || e.For("wizards") != 18 || e.For("elementals") != 15 {
		t.Errorf("windmill L2 grainPerHour %+v", e)
	}
	if e := w.Overrides["economic"]["grainPerHour"]; e.Base != 14 || e.For("knights") != 21 {
		t.Errorf("windmill L2 economic %+v", e)
	}
	if w.Overrides["tactical"]["grainPerHour"].Base != 14 {
		t.Error("tactical profile must mirror economic")
	}
	if e := tableOf(t, l, "warehouse").Levels[0].Effects["resourceCapacity"]; e.Base != 5000 || e.For("knights") != 10000 {
		t.Errorf("warehouse L1 capacity %+v", e)
	}
}

// ML-D04: units by category, group and level; names from the roster.
func TestMyLandsPackUnits(t *testing.T) {
	l := loadMyLands(t)
	if len(l.UnitDefs) != 88 {
		t.Fatalf("unitDefs = %d, want 88 (8 categories x (4 player + 3 monster + 4 castle))", len(l.UnitDefs))
	}
	byID := map[string]UnitDef{}
	names := 0
	for _, u := range l.UnitDefs {
		byID[u.ID] = u
		names += len(u.Names)
	}
	if names != 280 {
		t.Errorf("roster names = %d, want 280", names)
	}
	if n := byID["scavenger_1"].Names["knights"]["ru"]; n != "Прислужник" {
		t.Errorf("scavenger_1 knights name %q", n)
	}
	c := byID["scavenger_1"].Params["capacity"]
	if c.Base != 50 || c.For("knights") != 100 {
		t.Errorf("carrier capacity %+v", c)
	}
	if r := byID["healer_1"].Params["resurrectCount"]; r.Base != 1 || r.For("elves") != 2 {
		t.Errorf("healer resurrect %+v", r)
	}
	if a := byID["miner_1"].Params["attackMin"]; a.Base != 3 || a.For("demons") != 5 {
		t.Errorf("mercenary attackMin %+v", a)
	}
	if m := byID["mage_1"].Params["towerReduction"]; m.Base != 10 || m.For("dark_elves") != 20 {
		t.Errorf("mage tower reduction %+v", m)
	}
	if o := byID["range_1"].Overrides["economic"].Params["attackMin"]; o.Base != 15 {
		t.Errorf("archer economic attackMin %+v", o)
	}
	if _, ok := byID["melee_1"].Params["capacity"]; ok {
		t.Error("blank cells must stay absent")
	}
	if _, ok := byID["melee_1"].Cost["iron"]; ok {
		t.Error("blank iron cost must stay absent")
	}
	if len(byID["scavenger_castle_4"].Params) == 0 || len(byID["scavenger_monster_3"].Params) == 0 {
		t.Error("monster and castle groups missing")
	}
	if _, ok := byID["scavenger_monster_4"]; ok {
		t.Error("monsters have levels 1..3 only")
	}
}

func TestMyLandsPackNotes(t *testing.T) {
	l := loadMyLands(t)
	found := false
	for k := range l.Strings {
		if strings.HasPrefix(k, "unknown.") {
			found = true
		}
	}
	if !found {
		t.Error("UNKNOWN items must be listed in strings under unknown.*")
	}
}

// ML-D08: eight profiles; no invented multipliers; default combat is PROPOSED (TARGET_PROFILE A-01).
func TestMyLandsPackProfiles(t *testing.T) {
	l := loadMyLands(t)
	want := []string{"miner", "combat", "economic", "tactical", "heroic", "strategic", "operational", "faction_war"}
	if len(l.ServerProfiles) != len(want) {
		t.Fatalf("profiles = %d, want %d", len(l.ServerProfiles), len(want))
	}
	for i, id := range want {
		s := l.ServerProfiles[i]
		if s.ID != id {
			t.Errorf("profile[%d] = %s, want %s", i, s.ID, id)
		}
		if len(s.Multipliers) != 0 {
			t.Errorf("profile %s has invented multipliers", id)
		}
		if s.Name["ru"] == "" || s.Desc["ru"] == "" {
			t.Errorf("profile %s needs name and desc", id)
		}
		if s.Default != (id == "combat") {
			t.Errorf("profile %s default = %v", id, s.Default)
		}
	}
	if !l.ServerProfiles[1].Proposed {
		t.Error("default profile combat must be PROPOSED")
	}
	if len(l.ParamDefs) == 0 {
		t.Fatal("paramDefs missing")
	}
	for _, d := range l.ParamDefs {
		if !d.Proposed || d.Default != 1 {
			t.Errorf("paramDef %s must be PROPOSED with default 1", d.ID)
		}
	}
	if _, err := l.ResolveProfile("", nil); err != nil {
		t.Fatal(err)
	}
}

// ML-D09 / CS-T23: paid service catalog; prices UNKNOWN; vacation levels and renewal rule.
func TestMyLandsPackServices(t *testing.T) {
	l := loadMyLands(t)
	groups := map[string]int{}
	byID := map[string]Service{}
	for _, s := range l.Services {
		groups[s.Group]++
		byID[s.ID] = s
		if !s.Proposed || s.Renewal != RenewalUpgradeReplaces {
			t.Errorf("service %s must be proposed with renewal rule", s.ID)
		}
		for _, lv := range s.Levels {
			if lv.Price != 0 || !lv.PriceUnknown {
				t.Errorf("service %s: price must stay UNKNOWN", s.ID)
			}
		}
	}
	for _, g := range []string{"premium", "global", "local", "hero_automation", "vacation"} {
		if groups[g] == 0 {
			t.Errorf("no services in group %s", g)
		}
	}
	v := byID["vacation"]
	days, months := []int64{15, 30, 60}, []int{1, 6, 12}
	if len(v.Levels) != 3 {
		t.Fatalf("vacation levels = %d", len(v.Levels))
	}
	for i, lv := range v.Levels {
		if lv.DurationSeconds != days[i]*86400 || lv.CooldownMonths != months[i] {
			t.Errorf("vacation level %d = %+v", i, lv)
		}
	}
	if v.Params["attackLockoutSeconds"].Base != 21600 {
		t.Error("vacation is forbidden 6 hours before an attack")
	}
	if byID["premium"].Levels[0].DurationSeconds != 0 || !byID["premium"].Levels[0].DurationUnknown {
		t.Error("premium duration is a CONFLICT and must stay unknown")
	}
}

func TestServiceValidation(t *testing.T) {
	base := func() *Pack {
		p := withMyLands(t)
		p.Services = []Service{{ID: "vac", Group: "vacation", Renewal: RenewalUpgradeReplaces, Levels: []ServiceLevel{
			{PriceUnknown: true, DurationSeconds: 100}, {PriceUnknown: true, DurationSeconds: 200}}}}
		return p
	}
	if _, err := Build(base()); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(p *Pack)
		want   string
	}{
		{"unknown price with value", func(p *Pack) { p.Services[0].Levels[0].Price = 5 }, "priceUnknown"},
		{"duration unknown with value", func(p *Pack) { p.Services[0].Levels[0].DurationUnknown = true }, "durationUnknown"},
		{"missing price", func(p *Pack) { p.Services[0].Levels[0].PriceUnknown = false }, "price must be >= 1"},
		{"bad renewal", func(p *Pack) { p.Services[0].Renewal = "forever" }, "renewal"},
		{"levels not stronger", func(p *Pack) { p.Services[0].Levels[1].DurationSeconds = 100 }, "stronger"},
		{"negative cooldown", func(p *Pack) { p.Services[0].Levels[0].CooldownMonths = -1 }, "cooldownMonths"},
		{"bad param name", func(p *Pack) { p.Services[0].Params = map[string]Num{"Bad": {Base: 1}} }, "parameter name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := base()
			c.mutate(p)
			expectErr(t, p, c.want)
		})
	}
}

// ML-M01: city layout values (source numbers plus PROPOSED P-005, P-009, P-011).
func TestMyLandsCityLayoutValues(t *testing.T) {
	l := loadMyLands(t).Params.CityLayout
	if l == nil || l.StartCells != 22 || l.CapitalCells != 51 || l.ExtraCities != 7 {
		t.Fatalf("layout %+v", l)
	}
	if l.LevelBuilding != "city_hall" || l.ExpandCost["science"] != 25000 {
		t.Fatalf("level building %q cost %v", l.LevelBuilding, l.ExpandCost)
	}
	if len(l.FieldLevelWeights) != len(l.MaxByLevel) {
		t.Fatalf("weights %v", l.FieldLevelWeights)
	}
}

// ML-M02: estate definitions (Grail 200 pearls per hour is the only source number; the rest is PROPOSED).
func TestMyLandsEstates(t *testing.T) {
	l := loadMyLands(t)
	byID := map[string]EstateDef{}
	for _, d := range l.Estates {
		byID[d.ID] = d
	}
	for _, id := range []string{"quarry", "adit", "gold_vein", "pit", "salt_lake", "grail"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("estate %q missing", id)
		}
	}
	if g := byID["grail"]; g.PerHour["pearl"][0] != 200 || g.SiteWeight != 0 || g.Renewable {
		t.Fatalf("grail %+v", g)
	}
	if p := byID["pit"]; p.Levels() != 5 || p.PerHour["gold"][4] != 1800 || p.PerHour["stone"][0] != 53 {
		t.Fatalf("pit %+v", p)
	}
	if byID["quarry"].BuildingCaps["merch_guild"] != 7 || byID["quarry"].Cells[0] != 0 {
		t.Fatalf("quarry %+v", byID["quarry"])
	}
	e := l.Params.Estates
	if e == nil || e.Renewal.Base != 200 || e.Renewal.Growth != 2 || e.Renewal.Days != 30 || len(e.DefensiveBuildings) != 3 {
		t.Fatalf("params %+v", e)
	}
}

// ML-M02 P-042, P-043: estates are the only holdings, capped by the central building level.
func TestMyLandsTerritoryRules(t *testing.T) {
	p := loadMyLands(t).Params
	if p.TerritoryCapBuilding != "city_hall" || p.TerritoriesPerLevel != 1 || p.TerritoryYieldPerHour != 0 || p.TerritoryYieldCapHours != 24 {
		t.Fatalf("territory params %+v", p)
	}
}

// T-037 CW-03 (P-056): in mylands a closed gate protects the city.
func TestMyLandsGateProtects(t *testing.T) {
	g := loadMyLands(t).Params.Gate
	if g == nil || !g.Protects || g.OpenSeconds != 300 || g.CloseSeconds != 21600 {
		t.Fatalf("gate %+v", g)
	}
}

// ML-M05 (PROPOSED P-073): the source gives no building times, so the pack derives them from the cost:
// seconds = max(10, round(60 × (cost/1000)^0.7)) where cost is the sum of the non-premium resources.
func TestMyLandsBuildTimesFollowTheCost(t *testing.T) {
	l := loadMyLands(t)
	timed := 0
	for _, tb := range l.BuildingTables {
		for _, lv := range tb.Levels {
			var cost int64
			for r, n := range lv.Cost {
				if rs := l.Resource(r); rs != nil && rs.Kind != "premium" {
					cost += n
				}
			}
			if cost <= 0 {
				if lv.TimeSeconds != 0 {
					t.Fatalf("%s level %d is free but takes %d s", tb.Building, lv.Level, lv.TimeSeconds)
				}
				continue
			}
			want := int64(math.Max(10, math.Round(60*math.Pow(float64(cost)/1000, 0.7))))
			if lv.TimeSeconds != want {
				t.Fatalf("%s level %d: %d s, want %d", tb.Building, lv.Level, lv.TimeSeconds, want)
			}
			timed++
		}
	}
	if timed < 400 {
		t.Fatalf("only %d timed levels", timed)
	}
}

// ML-M01 (P-058, P-061): quotas of deposit and dead cells and the deposit rule of the mines.
func TestMyLandsCellKinds(t *testing.T) {
	l := loadMyLands(t).Params.CityLayout
	want := map[string]int{"stone": 1, "grain": 1, "iron": 1, "dead": 2}
	for k, n := range want {
		if l.CellKinds[k] != n {
			t.Fatalf("cellKinds %v", l.CellKinds)
		}
	}
	if l.CapitalCellKinds["dead"] != 4 || l.CapitalCellKinds["stone"] != 1 {
		t.Fatalf("capitalCellKinds %v", l.CapitalCellKinds)
	}
	for b, r := range map[string]string{"mine_stone": "stone", "windmill": "grain", "mine_iron": "iron", "mine_gold": "gold"} {
		if l.DepositBuildings[b] != r {
			t.Fatalf("depositBuildings %v", l.DepositBuildings)
		}
	}
	if l.DepositFreeTech != "" {
		t.Fatalf("depositFreeTech %q: no science exists yet", l.DepositFreeTech)
	}
}

func TestMyLandsCellArtUsesHexAssets(t *testing.T) {
	l := loadMyLands(t)
	for _, key := range []string{
		"cell_terrain_forest", "cell_terrain_mountains", "cell_terrain_desert", "cell_terrain_steppe", "cell_terrain_underground",
		"cell_dead", "cell_deposit_gold", "cell_deposit_grain", "cell_deposit_iron", "cell_deposit_stone",
	} {
		path := l.Theme.Art[key]
		if !strings.HasPrefix(path, "terrain/cells_hex/") {
			t.Errorf("%s art path = %q, want hex asset", key, path)
			continue
		}
		if _, err := os.Stat(myLandsPackDir + "/assets/" + path); err != nil {
			t.Errorf("%s hex asset %q: %v", key, path, err)
		}
	}
}

func TestMyLandsCityTerrainBackgroundsExist(t *testing.T) {
	l := loadMyLands(t)
	for _, terrain := range []string{"forest", "mountains", "desert", "steppe", "underground"} {
		key := "city_background_" + terrain
		path := l.Theme.Art[key]
		if !strings.HasPrefix(path, "terrain/city-backgrounds/") {
			t.Errorf("%s art path = %q, want generated city background", key, path)
			continue
		}
		if _, err := os.Stat(myLandsPackDir + "/assets/" + path); err != nil {
			t.Errorf("%s background %q: %v", key, path, err)
		}
	}
}

func TestMyLandsPlayableCityGateArtUsesRaceSprites(t *testing.T) {
	l := loadMyLands(t)
	for race, spriteRace := range map[string]string{"knights": "knight", "elves": "elf", "demons": "demon", "undead": "undead"} {
		art, ok := l.UI.CityGateArt[race]
		if !ok {
			t.Fatalf("missing city gate art for %s", race)
		}
		want := map[string]string{
			"wall":   "terrain/wall_" + spriteRace + ".webp",
			"closed": "terrain/gate_" + spriteRace + "_closed.webp",
			"open":   "terrain/gate_" + spriteRace + "_open.webp",
		}
		for name, path := range want {
			got := map[string]string{"wall": art.Wall, "closed": art.Closed, "open": art.Open}[name]
			if got != path {
				t.Errorf("%s %s art = %q, want %q", race, name, got, path)
				continue
			}
			if _, err := os.Stat(myLandsPackDir + "/assets/" + got); err != nil {
				t.Errorf("%s %s art %q: %v", race, name, got, err)
			}
		}
	}
}

// ML-M01 (P-063): the Terraformer building and its time per level come from the pack.
func TestMyLandsTerraformer(t *testing.T) {
	l := loadMyLands(t)
	if l.Params.CityLayout.TerraformBuilding != "terraformer" {
		t.Fatalf("terraformBuilding %q", l.Params.CityLayout.TerraformBuilding)
	}
	tb := tableOf(t, l, "terraformer")
	if got := tb.Levels[0].Effects["terraformSeconds"].Base; got != 345600 {
		t.Fatalf("level 1 terraformSeconds %v, want 345600 (4 days)", got)
	}
	if got := tb.Levels[1].Effects["terraformSeconds"].Base; got != 86400 {
		t.Fatalf("level 2 terraformSeconds %v, want 86400 (1 day)", got)
	}
}

// D-27: only four of the eight races are playable for now, two light and two dark; the other four stay in the pack.
func TestMyLandsPlayableRaces(t *testing.T) {
	l := loadMyLands(t)
	if len(l.Races) != 8 {
		t.Fatalf("%d races in the pack, want all 8 kept", len(l.Races))
	}
	enabled := map[string]int{}
	for _, r := range l.Races {
		if !r.Disabled {
			enabled[r.Faction]++
		}
	}
	if enabled["light"] != 2 || enabled["dark"] != 2 || len(enabled) != 2 {
		t.Fatalf("enabled races by faction %v, want 2 light and 2 dark", enabled)
	}
}

// P-075 (CUSTOMER_STATEMENT from the screenshot of the original city): a new capital can build at once.
func TestMyLandsStart(t *testing.T) {
	s := loadMyLands(t).Start
	if s.Resources["gold"] != 2000 || s.Resources["wood"] != 1900 || s.Resources["stone"] != 900 {
		t.Fatalf("start resources %v", s.Resources)
	}
	if s.Buildings["city_hall"] != 1 {
		t.Fatalf("start buildings %v, want the citadel at level 1", s.Buildings)
	}
	if s.Population != 310 {
		t.Fatalf("start population %d, want 310", s.Population)
	}
}

// ML-U02 art: the sprites in packs/mylands/assets are wired by race (theme.raceArt) and every file exists.
func TestMyLandsRaceArtPointsAtRealFiles(t *testing.T) {
	l := loadMyLands(t)
	art := l.Theme.RaceArt
	if len(art) == 0 {
		t.Fatal("theme.raceArt is empty")
	}
	for _, race := range []string{"knights", "elves", "demons", "undead"} {
		hall := art[race]["city_hall"]
		if hall["t1"] == "" || hall["build"] == "" {
			t.Fatalf("%s has no citadel art: %v", race, hall)
		}
		if art[race]["scavenger_1"]["default"] == "" {
			t.Fatalf("%s has no scavenger portrait", race)
		}
		for _, category := range []string{"melee", "cavalry", "flyer", "range", "healer", "miner", "mage"} {
			if art[race][category+"_1"]["default"] == "" {
				t.Errorf("%s has no %s portrait for the HUD roster", race, category)
			}
		}
	}
	for race, ents := range art {
		for ent, stages := range ents {
			for stage, path := range stages {
				if _, err := os.Stat(myLandsPackDir + "/assets/" + path); err != nil {
					t.Fatalf("raceArt.%s.%s.%s: %v", race, ent, stage, err)
				}
			}
		}
	}
}

// ML-M02 slice 14: the villages block (P-028, P-064, P-065, P-068).
func TestMyLandsVillages(t *testing.T) {
	v := loadMyLands(t).Params.Villages
	if v == nil || v.Count != 4 || len(v.Cells) != 6 || v.YieldBonusPct != 30 || v.DecaySeconds != 8*24*3600 || v.RepairPct != 50 {
		t.Fatalf("villages %+v", v)
	}
	if v.RequiresTech != "" {
		t.Fatalf("the science stub must stay empty until ML-D05: %q", v.RequiresTech)
	}
}

// Every terrain has a texture and every base resource an icon, and the files exist (the map and the HUD show them).
func TestMyLandsTerrainAndResourceArt(t *testing.T) {
	l := loadMyLands(t)
	for _, ter := range l.Terrains {
		path := l.Theme.Art[ter.ID]
		if path == "" {
			t.Errorf("terrain %s has no art", ter.ID)
			continue
		}
		if _, err := os.Stat(myLandsPackDir + "/assets/" + path); err != nil {
			t.Errorf("terrain %s art: %v", ter.ID, err)
		}
	}
	for _, id := range []string{"gold", "wood", "stone", "iron", "grain", "pearl", "science"} {
		path := l.Theme.Icons[id]
		if path == "" {
			t.Errorf("resource %s has no icon", id)
			continue
		}
		if _, err := os.Stat(myLandsPackDir + "/assets/" + path); err != nil {
			t.Errorf("resource %s icon: %v", id, err)
		}
	}
}
