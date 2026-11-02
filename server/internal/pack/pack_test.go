package pack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadMinimal(t *testing.T) *Pack {
	t.Helper()
	data, err := os.ReadFile("testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	p := &Pack{Params: Defaults()}
	if err := json.Unmarshal(data, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMinimalPackValid(t *testing.T) {
	data, _ := os.ReadFile("testdata/minimal.json")
	l, err := Parse(data)
	if err != nil {
		t.Fatalf("minimal pack invalid: %v", err)
	}
	if l.Building("hall") == nil || l.Unit("spear") == nil || l.Quest("q_army") == nil {
		t.Fatal("index lookups failed")
	}
	if len(l.Hash) != 64 {
		t.Fatal("hash missing")
	}
	// Defaults applied for params not in JSON.
	if l.Params.CombatRounds != Defaults().CombatRounds {
		t.Fatalf("default combatRounds not applied: %d", l.Params.CombatRounds)
	}
}

func TestCellArtThemeKeysValid(t *testing.T) {
	p := loadMinimal(t)
	p.Theme.Art = map[string]string{
		"cell_terrain_forest":    "terrain/cells/forest.webp",
		"cell_deposit_stone":     "terrain/cells/stone.webp",
		"cell_plain":             "terrain/cells/plain.webp",
		"cell_dead":              "terrain/cells/dead.webp",
		"city_background_forest": "terrain/city-backgrounds/forest.webp",
	}
	if errs := Validate(p); len(errs) > 0 {
		t.Fatalf("cell art keys rejected: %v", errs)
	}
}

func TestCityBackgroundThemeKeysRejectMalformedNames(t *testing.T) {
	p := loadMinimal(t)
	p.Theme.Art = map[string]string{"city_background_": "terrain/city-backgrounds/forest.webp"}
	if errs := Validate(p); len(errs) == 0 {
		t.Fatal("malformed city background theme key was accepted")
	}
}

func loadCombatBlock(t *testing.T) *CombatRules {
	t.Helper()
	data, err := os.ReadFile("testdata/combat_block.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	c := &CombatRules{}
	if err := dec.Decode(c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCombatBlockOptionalAndValid(t *testing.T) {
	p := loadMinimal(t)
	if p.Params.Combat != nil {
		t.Fatal("absent block must stay nil (legacy combat)")
	}
	if errs := Validate(p); len(errs) != 0 {
		t.Fatalf("pack without combat block: %v", errs)
	}
	p.Params.Combat = loadCombatBlock(t)
	if errs := Validate(p); len(errs) != 0 {
		t.Fatalf("pack with a valid combat block: %v", errs)
	}
}

func TestCombatBlockValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(c *CombatRules)
		want   string
	}{
		{"zero rounds", func(c *CombatRules) { c.MaxRounds = 0 }, "params.combat.maxRounds"},
		{"zero defence cap", func(c *CombatRules) { c.DefenseCap = 0 }, "params.combat.defenseCap"},
		{"scroll cap below cap", func(c *CombatRules) { c.ScrollDefenseCap = 40 }, "params.combat.scrollDefenseCap"},
		{"hp cap", func(c *CombatRules) { c.MaxHPReductionPct = 100 }, "params.combat.maxHpReductionPct"},
		{"attack cap missing", func(c *CombatRules) { c.MaxAttackReductionPct = 0 }, "params.combat.maxAttackReductionPct"},
		{"pursuit unknown class", func(c *CombatRules) { c.Pursuit = map[string]string{"dragon": "infantry"} }, "params.combat.pursuit"},
		{"pursuit self", func(c *CombatRules) { c.Pursuit = map[string]string{"infantry": "infantry"} }, "params.combat.pursuit"},
		{"terrain unknown", func(c *CombatRules) { c.TerrainAttackPct = map[string]map[string]float64{"moon": {"infantry": 10}} }, "unknown terrain"},
		{"terrain pct", func(c *CombatRules) { c.TerrainAttackPct["forest"]["infantry"] = -99 }, "terrainAttackPct.forest.infantry"},
		{"homeland race", func(c *CombatRules) { c.HomeLand = map[string][]string{"forest": {"orc"}} }, `unknown race "orc"`},
		{"fort length", func(c *CombatRules) { c.FortDefenseBonus = c.FortDefenseBonus[:2] }, "same length"},
		{"fort building", func(c *CombatRules) { c.FortBuilding = "castle" }, "fortBuilding"},
		{"fort levels", func(c *CombatRules) {
			c.FortKills = make([]int64, 11)
			c.FortDefenseBonus = make([]float64, 11)
		}, "allows 10"},
		{"fort negative", func(c *CombatRules) { c.FortKills[1] = -1 }, "fortKills[1]"},
		{"fort building without table", func(c *CombatRules) { c.FortKills, c.FortDefenseBonus = nil, nil }, "without fortKills"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := loadMinimal(t)
			c := loadCombatBlock(t)
			tc.mutate(c)
			p.Params.Combat = c
			expectErr(t, p, tc.want)
		})
	}
}

func TestHashStable(t *testing.T) {
	data, _ := os.ReadFile("testdata/minimal.json")
	a, _ := Parse(data)
	b, _ := Parse(a.JSON())
	if a.Hash != b.Hash {
		t.Fatal("canonical re-encoding changed hash")
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := Parse([]byte(`{"formatVersion":1,"evil":"code()"}`))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func expectErr(t *testing.T, p *Pack, substr string) {
	t.Helper()
	errs := Validate(p)
	for _, e := range errs {
		if strings.Contains(e, substr) {
			return
		}
	}
	t.Fatalf("expected error containing %q, got %v", substr, errs)
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(p *Pack)
		want   string
	}{
		{"dup id", func(p *Pack) { p.Units[0].ID = "hall" }, "duplicate id"},
		{"no enabled race", func(p *Pack) {
			for i := range p.Races {
				p.Races[i].Disabled = true
			}
		}, "at least one race must be enabled"},
		{"bad cost resource", func(p *Pack) { p.Buildings[0].Cost.Base["stone"] = 5 }, `unknown resource "stone"`},
		{"bad requirement", func(p *Pack) {
			p.Buildings[1].Requires = []Requirement{{Type: "tech", ID: "nope", Level: 1}}
		}, `unknown tech "nope"`},
		{"req level too high", func(p *Pack) {
			p.Buildings[1].Requires = []Requirement{{Type: "building", ID: "hall", Level: 99}}
		}, "out of range"},
		{"cycle", func(p *Pack) {
			p.Buildings[0].Requires = []Requirement{{Type: "building", ID: "barracks", Level: 1}}
		}, "dependency cycle"},
		{"bad modifier target", func(p *Pack) { p.Races[0].Modifiers[0].Target = "production.mana" }, "invalid modifier target"},
		{"bad modifier op", func(p *Pack) { p.Races[0].Modifiers[0].Op = "mul" }, "op"},
		{"premium tradable", func(p *Pack) { p.Resources[3].Tradable = true }, "premium"},
		{"growth range", func(p *Pack) { p.Buildings[0].Cost.Growth = 0.5 }, "cost.growth"},
		{"unit trainedIn", func(p *Pack) { p.Units[0].TrainedIn = "castle" }, "trainedIn"},
		{"neutral guard", func(p *Pack) { p.Neutrals[0].Levels[0].Guards["dragon"] = 1 }, "unknown guard unit"},
		{"level sequence", func(p *Pack) { p.Neutrals[0].Levels[1].Level = 5 }, "consecutive"},
		{"quest cycle", func(p *Pack) { p.Quests[0].Requires = []string{"q_army"} }, "prerequisite cycle"},
		{"start building level", func(p *Pack) { p.Start.Buildings["hall"] = 50 }, "start.buildings"},
		{"missing locale", func(p *Pack) { p.Locales = []string{"en", "ru"} }, `missing text for locale "ru"`},
		{"palette", func(p *Pack) { p.Theme.Palette["bg"] = "red" }, "invalid colour"},
		{"icon path traversal", func(p *Pack) { p.Theme.Icons = map[string]string{"wood": "../../etc/passwd"} }, "relative"},
		{"art unknown entity", func(p *Pack) { p.Theme.Art = map[string]string{"dragon": "units/dragon.webp"} }, `theme.art: unknown entity "dragon"`},
		{"cell art key malformed", func(p *Pack) { p.Theme.Art = map[string]string{"cell_terrain_": "terrain/cells/forest.webp"} }, `theme.art: unknown entity "cell_terrain_"`},
		{"art bad path", func(p *Pack) { p.Theme.Art = map[string]string{"spear": "units/Spear Man.exe"} }, "relative asset path"},
		{"own travel floor above general", func(p *Pack) { p.Params.MinTravelSeconds = 60; p.Params.MinTravelOwnSeconds = 61 }, "minTravelOwnSeconds"},
		{"recall lock range", func(p *Pack) { p.Params.RecallLockSeconds = -1 }, "recallLockSeconds"},
		{"burn range", func(p *Pack) { p.Params.BurnPct = 101 }, "burnPct"},
		{"rest range", func(p *Pack) { p.Params.RestSeconds = 3601 }, "restSeconds"},
		{"food resource", func(p *Pack) { p.Params.FoodResource = "bread" }, "foodResource"},
		{"tick alignment", func(p *Pack) { p.Params.EconomyTickSeconds = 700 }, "divide 86400"},
		{"screen", func(p *Pack) { p.UI.Screens = append(p.UI.Screens, "casino") }, "unknown screen"},
		{"gate art unknown race", func(p *Pack) {
			p.UI.CityGateArt = map[string]CityGateArt{"orcs": {Wall: "terrain/wall.webp", Closed: "terrain/closed.webp", Open: "terrain/open.webp"}}
		}, `ui.cityGateArt: unknown race "orcs"`},
		{"gate art path traversal", func(p *Pack) {
			p.UI.CityGateArt = map[string]CityGateArt{"human": {Wall: "../../wall.webp", Closed: "terrain/closed.webp", Open: "terrain/open.webp"}}
		}, "must be relative"},
		{"format version", func(p *Pack) { p.FormatVersion = 99 }, "formatVersion"},
		{"migration target", func(p *Pack) {
			p.Migrations = []Migration{{FromVersion: "0.9.0", Renames: map[string]string{"old": "missing"}}}
		}, "targets unknown id"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := loadMinimal(t)
			c.mutate(p)
			expectErr(t, p, c.want)
		})
	}
}

// TestShippedPacks validates every pack in the repository's packs/ directory.
func TestShippedPacks(t *testing.T) {
	dirs, _ := filepath.Glob("../../../packs/*/pack.json")
	for _, d := range dirs {
		t.Run(filepath.Base(filepath.Dir(d)), func(t *testing.T) {
			l, err := LoadFile(d)
			if err != nil {
				t.Fatal(err)
			}
			// every referenced asset file must exist next to the pack
			for _, m := range []map[string]string{l.Theme.Icons, l.Theme.Art} {
				for id, rel := range m {
					if strings.HasPrefix(rel, "glyph:") {
						continue
					}
					if _, err := os.Stat(filepath.Join(filepath.Dir(d), "assets", rel)); err != nil {
						t.Errorf("asset for %s missing: %s", id, rel)
					}
				}
			}
			for race, art := range l.UI.CityGateArt {
				for state, rel := range map[string]string{"wall": art.Wall, "closed": art.Closed, "open": art.Open} {
					if _, err := os.Stat(filepath.Join(filepath.Dir(d), "assets", rel)); err != nil {
						t.Errorf("gate asset for %s/%s missing: %s", race, state, rel)
					}
				}
			}
		})
	}
}
