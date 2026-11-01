package game_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// newParamsEnv builds a world whose pack params are changed by mut (CS-T07).
func newParamsEnv(t *testing.T, mut func(*pack.Params)) *env {
	t.Helper()
	db := testutil.DB(t, "mtiming")
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(db, clk, testutil.Logger())
	lp, err := pack.LoadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	if mut != nil {
		mut(&lp.Params)
	}
	lp, err = pack.Build(lp.Pack)
	if err != nil {
		t.Fatal(err)
	}
	wid, err := s.CreateWorld(ctx, "mtiming", "Timing", lp, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, clk: clk, world: wid, p: lp}
}

func (e *env) sendAttack(a player, x, y int, n int64) *game.Mission {
	e.t.Helper()
	return e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: x, Y: y, Units: map[string]int64{"rider": n}})
	}).(*game.Mission)
}

func (e *env) recall(a player, id int64) error {
	_, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Recall(id) })
	return err
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.s.DB.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// CS-T07: second boundary of recall without a lock (default behaviour).
func TestRecallSecondBoundaryWithoutLock(t *testing.T) {
	e := newParamsEnv(t, nil)
	a, d := e.player("att"), e.player("def")
	e.setUnits(a, map[string]int64{"rider": 10})
	dx, dy := e.location(d)
	m1, m2, m3 := e.sendAttack(a, dx, dy, 1), e.sendAttack(a, dx, dy, 1), e.sendAttack(a, dx, dy, 1)
	e.clk.Set(m1.ArriveAt.Add(-time.Second))
	if err := e.recall(a, m1.ID); err != nil {
		t.Fatalf("recall at ArriveAt-1s: %v", err)
	}
	if code(e.recall(a, m1.ID)) != "not_recallable" {
		t.Fatal("repeated recall must be refused")
	}
	e.clk.Set(m2.ArriveAt)
	if c := code(e.recall(a, m2.ID)); c != "already_arrived" {
		t.Fatalf("recall at ArriveAt: %s", c)
	}
	e.clk.Set(m3.ArriveAt.Add(time.Second))
	if c := code(e.recall(a, m3.ID)); c != "already_arrived" {
		t.Fatalf("recall at ArriveAt+1s: %s", c)
	}
}

// CS-T07: recall lock is a pack parameter; zero keeps the old behaviour.
func TestRecallLockFromPack(t *testing.T) {
	e := newParamsEnv(t, func(p *pack.Params) { p.RecallLockSeconds = 60 })
	a, d := e.player("att"), e.player("def")
	e.setUnits(a, map[string]int64{"rider": 10})
	dx, dy := e.location(d)
	m1, m2, m3 := e.sendAttack(a, dx, dy, 1), e.sendAttack(a, dx, dy, 1), e.sendAttack(a, dx, dy, 1)
	e.clk.Set(m1.ArriveAt.Add(-61 * time.Second))
	if err := e.recall(a, m1.ID); err != nil {
		t.Fatalf("recall before the lock: %v", err)
	}
	e.clk.Set(m2.ArriveAt.Add(-60 * time.Second))
	if c := code(e.recall(a, m2.ID)); c != "recall_locked" {
		t.Fatalf("recall at lock start: %s", c)
	}
	e.clk.Set(m3.ArriveAt.Add(-time.Second))
	if c := code(e.recall(a, m3.ID)); c != "recall_locked" {
		t.Fatalf("recall at ArriveAt-1s: %s", c)
	}
}

// CS-T07: an arrive event that fires after a recall resolves nothing.
func TestStaleArriveEventAfterRecall(t *testing.T) {
	e := newParamsEnv(t, nil)
	a, d := e.player("att"), e.player("def")
	e.setUnits(a, map[string]int64{"rider": 10})
	dx, dy := e.location(d)
	m := e.sendAttack(a, dx, dy, 10)
	e.clk.Advance(5 * time.Second)
	if err := e.recall(a, m.ID); err != nil {
		t.Fatal(err)
	}
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if n := e.count(`SELECT count(*) FROM reports`); n != 0 {
		t.Fatalf("stale arrive event produced %d reports", n)
	}
	if n := e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1 AND reason<>'mission_return'`, "mission:"+strconv.FormatInt(m.ID, 10)); n != 0 {
		t.Fatalf("recalled mission moved resources: %d ledger rows", n)
	}
	e.clk.Advance(24 * time.Hour)
	e.processAll()
	if v := e.view(a); v.City.Units["rider"] != 10 {
		t.Fatalf("units after recall: %v", v.City.Units)
	}
	if n := e.count(`SELECT count(*) FROM missions WHERE id=$1 AND status='done'`, m.ID); n != 1 {
		t.Fatal("recalled mission must end done")
	}
}

// CS-T07: a replayed arrive or return event, processed twice in parallel,
// resolves the mission once and grants cargo once.
func TestReplayedEventsParallelProcess(t *testing.T) {
	e := newParamsEnv(t, nil)
	a, d := e.player("att"), e.player("def")
	e.setUnits(a, map[string]int64{"rider": 50})
	dx, dy := e.location(d)
	m := e.sendAttack(a, dx, dy, 50)
	e.clk.Set(m.ArriveAt)
	e.processAll()
	ref := "mission:" + strconv.FormatInt(m.ID, 10)
	reports := e.count(`SELECT count(*) FROM reports`)
	ledger := e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1`, ref)
	defRes := e.view(d).Resources
	if reports == 0 || ledger == 0 {
		t.Fatalf("battle not resolved: reports %d ledger %d", reports, ledger)
	}
	parallel := func(pid int64) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); _, errs[i] = e.s.Process(ctx, pid) }()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Error(err)
			}
		}
	}
	e.exec(`UPDATE game_events SET status='pending' WHERE kind='mission_arrive' AND ref_id=$1`, m.ID)
	parallel(d.pid)
	if n := e.count(`SELECT count(*) FROM reports`); n != reports {
		t.Fatalf("arrive replay changed reports %d -> %d", reports, n)
	}
	if n := e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1`, ref); n != ledger {
		t.Fatalf("arrive replay changed ledger %d -> %d", ledger, n)
	}
	if got := e.view(d).Resources; got["wood"] != defRes["wood"] {
		t.Fatalf("arrive replay plundered twice: %v -> %v", defRes, got)
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	units := e.view(a).City.Units["rider"]
	wood := e.view(a).Resources["wood"]
	returns := e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1 AND reason='mission_return'`, ref)
	e.exec(`UPDATE game_events SET status='pending' WHERE kind='mission_return' AND ref_id=$1`, m.ID)
	parallel(a.pid)
	if got := e.view(a).City.Units["rider"]; got != units {
		t.Fatalf("return replay changed units %d -> %d", units, got)
	}
	if got := e.view(a).Resources["wood"]; got != wood {
		t.Fatalf("return replay granted cargo twice: %d -> %d", wood, got)
	}
	if n := e.count(`SELECT count(*) FROM resource_ledger WHERE ref=$1 AND reason='mission_return'`, ref); n != returns || returns != 1 {
		t.Fatalf("mission_return ledger rows %d -> %d, want 1", returns, n)
	}
}

// secondCity inserts a city one tile away from the player's first city (test setup only).
func (e *env) secondCity(p player) player {
	e.t.Helper()
	x, y := e.location(p)
	var nx, ny int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id IS NULL AND city_id IS NULL AND owner_player_id IS NULL
		AND terrain IN ('plains','forest') AND abs(x-$2)+abs(y-$3)=1 LIMIT 1`, e.world, x, y).Scan(&nx, &ny); err != nil {
		e.t.Fatal(err)
	}
	var id int64
	if err := e.s.DB.QueryRow(ctx, `INSERT INTO cities(world_id, player_id, name, x, y, resources, population, econ_updated_at, buildings, units)
		SELECT world_id, player_id, 'Second', $2, $3, resources, population, econ_updated_at, buildings, '{}' FROM cities WHERE id=$1 RETURNING id`,
		p.city, nx, ny).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE tiles SET city_id=$4 WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, nx, ny, id)
	return player{acc: p.acc, pid: p.pid, city: id}
}

func (e *env) relocate(from, to player, n int64) *game.Mission {
	e.t.Helper()
	var x, y int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, to.city).Scan(&x, &y); err != nil {
		e.t.Fatal(err)
	}
	return e.mustCity(from, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "reinforce", X: x, Y: y, Units: map[string]int64{"rider": n}})
	}).(*game.Mission)
}

// CS-T07: own and allied travel floor is a separate pack parameter.
func TestOwnCityTravelFloor(t *testing.T) {
	for _, tc := range []struct {
		own  int
		want time.Duration
	}{{0, 900 * time.Second}, {450, 450 * time.Second}} {
		e := newParamsEnv(t, func(p *pack.Params) { p.MinTravelSeconds = 900; p.MinTravelOwnSeconds = tc.own })
		a := e.player("mover")
		b := e.secondCity(a)
		e.setUnits(a, map[string]int64{"rider": 5})
		m := e.relocate(a, b, 1)
		if got := m.ArriveAt.Sub(m.DepartAt); got != tc.want {
			t.Fatalf("own floor %d: travel %v, want %v", tc.own, got, tc.want)
		}
	}
}

// CS-T07: rest after an own relocation blocks new missions from the target city.
func TestRestAfterOwnRelocation(t *testing.T) {
	e := newParamsEnv(t, func(p *pack.Params) { p.RestSeconds = 60 })
	a, d := e.player("mover"), e.player("def")
	b := e.secondCity(a)
	e.setUnits(a, map[string]int64{"rider": 5})
	m := e.relocate(a, b, 5)
	e.clk.Set(m.ArriveAt)
	e.mustCity(b, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil })
	dx, dy := e.location(d)
	send := func() error {
		_, err := e.city(b, func(c game.PCtx, ci *game.City) (any, error) {
			return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: dx, Y: dy, Units: map[string]int64{"rider": 1}})
		})
		return err
	}
	if c := code(send()); c != "resting" {
		t.Fatalf("send during rest: %s", c)
	}
	e.clk.Set(m.ArriveAt.Add(59 * time.Second))
	if c := code(send()); c != "resting" {
		t.Fatalf("send at +59s: %s", c)
	}
	e.clk.Set(m.ArriveAt.Add(60 * time.Second))
	if err := send(); err != nil {
		t.Fatalf("send after rest: %v", err)
	}
}
