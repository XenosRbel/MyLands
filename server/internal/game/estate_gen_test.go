package game_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// newEstateEnv is newEnv with outer estates (ML-M02): a dense site chance keeps the tests small.
func newEstateEnv(t *testing.T) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["params"].(map[string]any)["territoryCapBuilding"] = "hall"
	m["params"].(map[string]any)["territoriesPerLevel"] = 1
	m["params"].(map[string]any)["territoryYieldPerHour"] = 0
	m["params"].(map[string]any)["estates"] = pack.EstateParams{SiteChancePermille: 100,
		Renewal: pack.EstateRenewal{Base: 200, Growth: 2, Days: 30}, DefensiveBuildings: []string{"barracks"}, CaptureDamageLevels: 1}
	m["estates"] = []pack.EstateDef{
		{ID: "quarry", Kind: "mine", Resource: "wood", PerHour: map[string][]int64{"wood": {264}}, Cells: []int{0},
			LifetimeDays: [2]int{15, 45}, Renewable: true, Tunnel: true, SiteWeight: 50, StartBuildings: map[string]int{"hall": 1}, BuildingCaps: map[string]int{"hall": 3}},
		{ID: "lake", Kind: "lake", Resource: "gem", PerHour: map[string][]int64{"gem": {10}}, Cells: []int{4}, LifetimeDays: [2]int{7, 21}, SiteWeight: 30},
		{ID: "pit", Kind: "pit", ResourcePool: []string{"wood", "gold"}, LevelWeights: []int{35, 25, 20, 12, 8},
			PerHour: map[string][]int64{"wood": {1, 2, 3, 4, 5}, "gold": {1, 2, 3, 4, 5}}, Cells: []int{6, 8, 10, 12, 14},
			LifetimeDays: [2]int{3, 60}, Renewable: true, Tunnel: true, SiteWeight: 50, AllowedBuildings: []string{"lumber", "farm"}, BuildingCaps: map[string]int{"lumber": 3}},
	}
	b, _ := json.Marshal(m)
	p, err := pack.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	db := testutil.DB(t, "game")
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(db, clk, testutil.Logger())
	wid, err := s.CreateWorld(ctx, "test", "Test", p, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, clk: clk, world: wid, p: p}
}

func (e *env) estateSites(world int64) map[[2]int]string {
	e.t.Helper()
	rows, err := e.s.DB.Query(ctx, `SELECT x, y, kind || ':' || level || ':' || coalesce(resource_id,'') FROM estates WHERE world_id=$1 ORDER BY x, y`, world)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[[2]int]string{}
	for rows.Next() {
		var x, y int
		var s string
		if err := rows.Scan(&x, &y, &s); err != nil {
			e.t.Fatal(err)
		}
		out[[2]int{x, y}] = s
	}
	return out
}

// ML-M02 slice 5: a new world gets estate sites on free passable tiles.
func TestWorldCreationSpawnsEstates(t *testing.T) {
	e := newEstateEnv(t)
	sites := e.estateSites(e.world)
	if len(sites) < 5 {
		t.Fatalf("%d estates, want some", len(sites))
	}
	if n := e.count(`SELECT count(*) FROM estates es JOIN tiles t ON t.world_id=es.world_id AND t.x=es.x AND t.y=es.y
		WHERE es.world_id=$1 AND (t.neutral_id IS NOT NULL OR t.city_id IS NOT NULL OR t.terrain='lake')`, e.world); n != 0 {
		t.Fatalf("%d estates on neutral, city or impassable tiles", n)
	}
	if n := e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND (spawned_at <> $2 OR expires_at < spawned_at + interval '15 days' OR expires_at > spawned_at + interval '45 days 1 second')
		AND kind='quarry'`, e.world, e.clk.Now()); n != 0 {
		t.Fatalf("%d quarries with a wrong life", n)
	}
	if n := e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND kind='pit' AND resource_id IS NULL`, e.world); n != 0 {
		t.Fatalf("%d pits without a resource", n)
	}
	if n := e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND kind='quarry' AND tunnel_state IS DISTINCT FROM 'closed'`, e.world); n != 0 {
		t.Fatalf("%d quarries without a closed tunnel", n)
	}
}

func TestEstateSpawnIsDeterministicPerSeed(t *testing.T) {
	e := newEstateEnv(t)
	second, err := e.s.CreateWorld(ctx, "again", "Again", e.p, 1, 1) // same seed, same pack
	if err != nil {
		t.Fatal(err)
	}
	a, b := e.estateSites(e.world), e.estateSites(second)
	if len(a) != len(b) {
		t.Fatalf("%d vs %d estates", len(a), len(b))
	}
	for k, v := range a {
		if b[k] != v {
			t.Fatalf("estate at %v differs: %q vs %q", k, v, b[k])
		}
	}
	third, err := e.s.CreateWorld(ctx, "other", "Other", e.p, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	same := 0
	for k, v := range e.estateSites(third) {
		if a[k] == v {
			same++
		}
	}
	if same == len(a) {
		t.Fatal("another seed must give another set of estates")
	}
}

func TestCapitalNeverSpawnsOnEstateTile(t *testing.T) {
	e := newEstateEnv(t)
	for i := 0; i < 15; i++ {
		e.player("sp" + string(rune('a'+i)))
	}
	if n := e.count(`SELECT count(*) FROM cities c JOIN estates es ON es.world_id=c.world_id AND es.x=c.x AND es.y=c.y WHERE c.world_id=$1`, e.world); n != 0 {
		t.Fatalf("%d cities stand on estate tiles", n)
	}
}

func TestBackfillEstatesIsIdempotent(t *testing.T) {
	e := newEstateEnv(t)
	want := e.estateSites(e.world)
	e.exec(`DELETE FROM estate_buildings WHERE estate_id IN (SELECT id FROM estates WHERE world_id=$1)`, e.world)
	e.exec(`DELETE FROM estates WHERE world_id=$1`, e.world) // a world created before the estates existed
	if n, err := e.s.BackfillEstates(ctx, e.world); err != nil || n != len(want) {
		t.Fatalf("backfill: %d %v, want %d", n, err, len(want))
	}
	got := e.estateSites(e.world)
	if len(got) != len(want) {
		t.Fatalf("%d estates after backfill, want %d", len(got), len(want))
	}
	if n, err := e.s.BackfillEstates(ctx, e.world); err != nil || n != 0 {
		t.Fatalf("second backfill: %d %v, want 0", n, err)
	}
}
