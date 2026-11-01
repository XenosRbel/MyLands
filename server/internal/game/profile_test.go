package game_test

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// profilePack is the minimal pack plus two profiles, a production table and param defs.
func profilePack(t *testing.T) *pack.Loaded {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	def := func(id string) map[string]any {
		return map[string]any{"id": id, "min": 0.1, "max": 10, "default": 1}
	}
	m["paramDefs"] = []any{def("production_multiplier"), def("upkeep_multiplier"), def("build_speed_multiplier"), def("train_speed_multiplier")}
	m["serverProfiles"] = []any{
		map[string]any{"id": "base", "multipliers": map[string]any{}, "default": true, "proposed": true},
		map[string]any{"id": "rich", "multipliers": map[string]any{"production_multiplier": 2, "upkeep_multiplier": 0.5,
			"build_speed_multiplier": 2, "train_speed_multiplier": 4}},
	}
	m["buildingTables"] = []any{map[string]any{"building": "lumber", "levels": []any{map[string]any{"level": 1,
		"effects": map[string]any{"woodPerHour": 100}}}}}
	b, _ := json.Marshal(m)
	p, err := pack.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type snap struct {
	wood, upkeep float64
	build, train int64
}

// profileSnapshot creates a world with the given profile selection and reads one city state.
func profileSnapshot(t *testing.T, name string, sel *game.ProfileSelection) snap {
	t.Helper()
	db := testutil.DB(t, "game")
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(db, clk, testutil.Logger())
	p := profilePack(t)
	wid, err := s.CreateWorldWithProfile(ctx, name, name, p, 1, 1, sel)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, s: s, clk: clk, world: wid, p: p}
	pl := e.player(name)
	e.setUnits(pl, map[string]int64{"spear": 10})
	var out snap
	_, err = e.city(pl, func(c game.PCtx, ci *game.City) (any, error) {
		v, err := c.View(ci)
		if err != nil {
			return nil, err
		}
		out.wood, out.upkeep = v.Rates.Gross["wood"], v.Rates.Upkeep
		for _, b := range v.Buildings {
			if b.ID == "lumber" && b.Next != nil {
				out.build = b.Next.Seconds
			}
		}
		for _, u := range v.Units {
			if u.ID == "spear" {
				out.train = u.Seconds
			}
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProfileChangesMechanicsWithoutCode(t *testing.T) { // R-PROFILE-1
	none := profileSnapshot(t, "none", nil)
	base := profileSnapshot(t, "base", &game.ProfileSelection{ID: "base"})
	rich := profileSnapshot(t, "rich", &game.ProfileSelection{ID: "rich"})
	if none != base {
		t.Fatalf("default profile must equal no profile: %+v vs %+v", none, base)
	}
	if none.wood == 0 || none.upkeep == 0 || none.build == 0 || none.train == 0 {
		t.Fatalf("baseline is empty: %+v", none)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	if d := rich.wood - none.wood; d < 100-1e-6 { // table 100 x 2 minus table 100 x 1, before percent mods
		t.Fatalf("production: base %v rich %v", none.wood, rich.wood)
	}
	if !near(rich.upkeep, none.upkeep*0.5) {
		t.Fatalf("upkeep: base %v rich %v", none.upkeep, rich.upkeep)
	}
	if rich.build >= none.build || rich.train >= none.train {
		t.Fatalf("durations not shorter: base %+v rich %+v", none, rich)
	}
}

func TestProfileBonusApplies(t *testing.T) { // R-PROFILE-2
	rich := profileSnapshot(t, "rich", &game.ProfileSelection{ID: "rich"})
	b := profileSnapshot(t, "bonus", &game.ProfileSelection{ID: "rich", Bonuses: map[string]float64{"upkeep_multiplier": 2}})
	if math.Abs(b.upkeep-rich.upkeep*2) > 1e-6 {
		t.Fatalf("bonus upkeep %v want %v", b.upkeep, rich.upkeep*2)
	}
}

func TestProfileStoredAndBonusRejected(t *testing.T) { // R-PROFILE-3
	db := testutil.DB(t, "game")
	s := game.New(db, platform.NewFakeClock(time.Now()), testutil.Logger())
	p := profilePack(t)
	if _, err := s.CreateWorldWithProfile(ctx, "bad", "bad", p, 1, 1, &game.ProfileSelection{ID: "rich", Bonuses: map[string]float64{"production_multiplier": 11}}); err == nil {
		t.Fatal("bonus above max must be rejected")
	}
	if _, err := s.CreateWorldWithProfile(ctx, "bad", "bad", p, 1, 1, &game.ProfileSelection{ID: "nope"}); err == nil {
		t.Fatal("unknown profile must be rejected")
	}
	var n int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM worlds WHERE slug='bad'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rejected world must not exist: %d %v", n, err)
	}
	wid, err := s.CreateWorldWithProfile(ctx, "ok", "ok", p, 1, 1, &game.ProfileSelection{ID: "rich", Bonuses: map[string]float64{"upkeep_multiplier": 1.5}})
	if err != nil {
		t.Fatal(err)
	}
	var code string
	var mult float64
	if err := db.QueryRow(ctx, `SELECT sp.code FROM worlds w JOIN server_profiles sp ON sp.id=w.profile_id WHERE w.id=$1`, wid).Scan(&code); err != nil || code != "rich" {
		t.Fatalf("profile_id: %q %v", code, err)
	}
	if err := db.QueryRow(ctx, `SELECT multiplier::float8 FROM world_profile_bonuses WHERE world_id=$1 AND param_id='upkeep_multiplier'`, wid).Scan(&mult); err != nil || mult != 1.5 {
		t.Fatalf("bonus row: %v %v", mult, err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO world_profile_bonuses(world_id, param_id, multiplier) VALUES ($1,'x_param',0)`, wid); err == nil {
		t.Fatal("multiplier 0 must violate CHECK")
	}
}
