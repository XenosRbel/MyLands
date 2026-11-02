package rules

import (
	"testing"

	"realmforge/server/internal/pack"
)

func testEstateDefs() ([]pack.EstateDef, *pack.EstateParams) {
	defs := []pack.EstateDef{
		{ID: "quarry", Kind: "mine", Resource: "stone", PerHour: map[string][]int64{"stone": {264}}, Cells: []int{0}, LifetimeDays: [2]int{15, 45}, SiteWeight: 25},
		{ID: "adit", Kind: "mine", Resource: "iron", PerHour: map[string][]int64{"iron": {144}}, Cells: []int{0}, LifetimeDays: [2]int{15, 45}, SiteWeight: 25},
		{ID: "pit", Kind: "pit", ResourcePool: []string{"stone", "iron", "gold"}, LevelWeights: []int{35, 25, 20, 12, 8},
			PerHour: map[string][]int64{"stone": {1, 2, 3, 4, 5}, "iron": {1, 2, 3, 4, 5}, "gold": {1, 2, 3, 4, 5}}, Cells: []int{6, 8, 10, 12, 14}, LifetimeDays: [2]int{3, 60}, SiteWeight: 50},
		{ID: "grail", Kind: "grail", Resource: "pearl", PerHour: map[string][]int64{"pearl": {200}}, Cells: []int{4}, LifetimeDays: [2]int{1, 1}, SiteWeight: 0},
	}
	return defs, &pack.EstateParams{SiteChancePermille: 20}
}

func TestEstateSiteDeterministicAndSeeded(t *testing.T) {
	defs, par := testEstateDefs()
	same, other := 0, 0
	for x := 0; x < 90; x++ {
		for y := 0; y < 30; y++ {
			a, okA := EstateSiteAt(par, defs, 7, x, y)
			b, okB := EstateSiteAt(par, defs, 7, x, y)
			if okA != okB || a.DefID != b.DefID || a.Level != b.Level || a.LifetimeSeconds != b.LifetimeSeconds || a.Resource != b.Resource {
				t.Fatalf("not deterministic at (%d,%d)", x, y)
			}
			if _, okC := EstateSiteAt(par, defs, 8, x, y); okC == okA {
				same++
			} else {
				other++
			}
		}
	}
	if other == 0 {
		t.Fatal("another seed must give another set of sites")
	}
}

func TestEstateSiteDensityTypesAndBounds(t *testing.T) {
	defs, par := testEstateDefs()
	byDef := map[string]int{}
	levels := make([]int, 6)
	sites, tiles := 0, 400*250
	for x := 0; x < 400; x++ {
		for y := 0; y < 250; y++ {
			s, ok := EstateSiteAt(par, defs, 3, x, y)
			if !ok {
				continue
			}
			sites++
			byDef[s.DefID]++
			var d pack.EstateDef
			for _, c := range defs {
				if c.ID == s.DefID {
					d = c
				}
			}
			if s.Level < 1 || s.Level > d.Levels() {
				t.Fatalf("%s level %d", d.ID, s.Level)
			}
			if d.ID == "pit" {
				levels[s.Level]++
			}
			lo, hi := int64(d.LifetimeDays[0])*86400, int64(d.LifetimeDays[1])*86400
			if s.LifetimeSeconds < lo || s.LifetimeSeconds > hi {
				t.Fatalf("%s lifetime %d outside [%d,%d]", d.ID, s.LifetimeSeconds, lo, hi)
			}
			if (d.Resource != "") != (s.Resource == d.Resource) {
				t.Fatalf("%s resource %q", d.ID, s.Resource)
			}
			if d.Resource == "" {
				ok := false
				for _, r := range d.ResourcePool {
					ok = ok || r == s.Resource
				}
				if !ok {
					t.Fatalf("pit resource %q outside the pool", s.Resource)
				}
			}
		}
	}
	if share := float64(sites) / float64(tiles); share < 0.018 || share > 0.022 {
		t.Fatalf("site share %.4f, want about 0.02", share)
	}
	if byDef["grail"] != 0 {
		t.Fatal("a type with weight 0 must never be generated")
	}
	for id, want := range map[string]float64{"quarry": 0.25, "adit": 0.25, "pit": 0.50} {
		if got := float64(byDef[id]) / float64(sites); got < want-0.03 || got > want+0.03 {
			t.Fatalf("%s share %.3f, want %.2f", id, got, want)
		}
	}
	pits := byDef["pit"]
	for lvl, want := range []float64{0, 0.35, 0.25, 0.20, 0.12, 0.08} {
		if lvl == 0 {
			continue
		}
		if got := float64(levels[lvl]) / float64(pits); got < want-0.03 || got > want+0.03 {
			t.Fatalf("pit level %d share %.3f, want %.2f", lvl, got, want)
		}
	}
}

func TestEstateSiteNoneWithoutChanceOrWeights(t *testing.T) {
	defs, par := testEstateDefs()
	par.SiteChancePermille = 0
	for x := 0; x < 50; x++ {
		if _, ok := EstateSiteAt(par, defs, 1, x, x); ok {
			t.Fatal("chance 0 must give no sites")
		}
	}
	par.SiteChancePermille = 1000
	for i := range defs {
		defs[i].SiteWeight = 0
	}
	if _, ok := EstateSiteAt(par, defs, 1, 3, 3); ok {
		t.Fatal("all weights 0 must give no sites")
	}
	if _, ok := EstateSiteAt(nil, defs, 1, 3, 3); ok {
		t.Fatal("a pack without estate params must give no sites")
	}
}
