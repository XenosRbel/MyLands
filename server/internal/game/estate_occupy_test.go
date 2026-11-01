package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

// nearestEstate returns the live quarry estate closest to the city of p, skipping the given tiles.
func (e *env) nearestEstate(p player, skip ...[2]int) (int, int) {
	e.t.Helper()
	return e.nearestEstateOf("quarry", p, skip...)
}

func (e *env) nearestEstateOf(kind string, p player, skip ...[2]int) (int, int) {
	e.t.Helper()
	ax, ay := e.location(p)
	rows, err := e.s.DB.Query(ctx, `SELECT x, y FROM estates WHERE world_id=$1 AND status='active' AND kind=$4 ORDER BY abs(x-$2)+abs(y-$3), x, y`, e.world, ax, ay, kind)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var x, y int
		if err := rows.Scan(&x, &y); err != nil {
			e.t.Fatal(err)
		}
		skipped := false
		for _, s := range skip {
			skipped = skipped || s == [2]int{x, y}
		}
		if !skipped {
			return x, y
		}
	}
	e.t.Fatal("no estate")
	return 0, 0
}

func (e *env) sendOccupy(p player, x, y int) (*game.Mission, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "occupy", X: x, Y: y, Units: map[string]int64{"spear": 5}, Cargo: pack.Amounts{}})
	})
	if err != nil {
		return nil, err
	}
	return out.(*game.Mission), nil
}

func (e *env) occupyEstate(p player, x, y int) *game.Mission {
	e.t.Helper()
	m, err := e.sendOccupy(p, x, y)
	if err != nil {
		e.t.Fatal(err)
	}
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	return m
}

func (e *env) missionStatus(id int64) string {
	e.t.Helper()
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM missions WHERE id=$1`, id).Scan(&st)
	return st
}

// ML-M02 slice 6: occupying a free estate opens a tenure and schedules its expiry.
func TestOccupyEstateOpensTenureAndExpiryEvent(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("occ")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	m := e.occupyEstate(a, x, y)
	if st := e.missionStatus(m.ID); st != "stationed" {
		t.Fatalf("mission status %q, want stationed", st)
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, a.pid) != 1 {
		t.Fatal("the tile must belong to the player")
	}
	if e.count(`SELECT count(*) FROM estate_tenures t JOIN estates es ON es.id=t.estate_id WHERE es.x=$1 AND es.y=$2 AND t.player_id=$3 AND t.ended_at IS NULL`, x, y, a.pid) != 1 {
		t.Fatal("one open tenure expected")
	}
	if e.count(`SELECT count(*) FROM game_events ev JOIN estate_tenures t ON t.id=ev.ref_id JOIN estates es ON es.id=t.estate_id
		WHERE ev.kind='estate_expire' AND ev.player_id=$1 AND ev.status='pending' AND ev.due_at=es.expires_at`, a.pid) != 1 {
		t.Fatal("one pending estate_expire event at the expiry time expected")
	}
}

func TestOccupyRejectsNonEstateAndSettleOnEstate(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("rej6")
	e.setUnits(a, map[string]int64{"spear": 20, "settler": 2})
	ax, ay := e.location(a)
	var px, py int
	if err := e.s.DB.QueryRow(ctx, `SELECT t.x, t.y FROM tiles t WHERE t.world_id=$1 AND t.neutral_id IS NULL AND t.city_id IS NULL AND t.terrain IN ('plains','forest')
		AND NOT EXISTS (SELECT 1 FROM estates es WHERE es.world_id=t.world_id AND es.x=t.x AND es.y=t.y)
		AND abs(t.x-$2)+abs(t.y-$3) BETWEEN 2 AND 8 ORDER BY t.x, t.y LIMIT 1`, e.world, ax, ay).Scan(&px, &py); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sendOccupy(a, px, py); code(err) != "not_an_estate" {
		t.Fatalf("occupy a plain tile: %v", err)
	}
	x, y := e.nearestEstate(a)
	_, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "settle", X: x, Y: y, Units: map[string]int64{"settler": 1}, Cargo: pack.Amounts{}})
	})
	if code(err) != "tile_occupied" {
		t.Fatalf("settle on an estate tile: %v", err)
	}
}

func TestOccupyEstateRespectsTerritoryCap(t *testing.T) {
	e := newEstateEnv(t) // hall level 1 gives a cap of 1
	a := e.player("cap6")
	e.setUnits(a, map[string]int64{"spear": 40})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	x2, y2 := e.nearestEstate(a, [2]int{x, y})
	if _, err := e.sendOccupy(a, x2, y2); code(err) != "territory_limit" {
		t.Fatalf("second estate with a cap of 1: %v", err)
	}
}

// ML-M02 slice 6: at the expiry time the estate ends, the owner loses it and the garrison leaves.
func TestEstateExpiryEscapesGarrison(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("exp6")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	m := e.occupyEstate(a, x, y)
	var expires time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE x=$1 AND y=$2`, x, y).Scan(&expires)
	e.clk.Set(expires.Add(time.Second))
	e.processAll()
	if e.count(`SELECT count(*) FROM estates WHERE x=$1 AND y=$2 AND status='ended' AND ended_at IS NOT NULL`, x, y) != 1 {
		t.Fatal("the estate must be ended")
	}
	if e.count(`SELECT count(*) FROM tiles WHERE x=$1 AND y=$2 AND owner_player_id IS NULL`, x, y) != 1 {
		t.Fatal("the tile must be free")
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='expired' AND ended_at IS NOT NULL`, a.pid) != 1 {
		t.Fatal("the tenure must end with the reason expired")
	}
	if st := e.missionStatus(m.ID); st != "returning" {
		t.Fatalf("garrison status %q, want returning", st)
	}
	if _, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Recall(m.ID) }); code(err) != "not_recallable" {
		t.Fatalf("the escape of an expired estate cannot be recalled: %v", err)
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if got := e.view(a).City.Units["spear"]; got != 20 {
		t.Fatalf("spears home: %d, want 20", got)
	}
}

// ML-M02 slice 6: an expiry event left over after the owner abandoned the estate does nothing.
func TestStaleExpiryAfterAbandonIsNoop(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("stale6")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	if _, err := e.pl(a, func(c game.PCtx) (any, error) { return nil, c.Abandon(x, y) }); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='abandoned'`, a.pid) != 1 {
		t.Fatal("abandon must close the tenure")
	}
	var expires time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE x=$1 AND y=$2`, x, y).Scan(&expires)
	e.clk.Set(expires.Add(time.Second))
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='expired'`, a.pid) != 0 {
		t.Fatal("a stale expiry must not end a closed tenure")
	}
	if _, err := e.sendOccupy(a, x, y); code(err) != "not_an_estate" {
		t.Fatalf("an expired estate cannot be occupied: %v", err)
	}
}

// ML-M02 slice 6 race: two players reach the same free estate together; one tenure wins.
func TestConcurrentOccupySameEstate(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("ra6"), e.player("rb6")
	e.setUnits(a, map[string]int64{"spear": 20})
	e.setUnits(b, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	ma, errA := e.sendOccupy(a, x, y)
	mb, errB := e.sendOccupy(b, x, y)
	if errA != nil || errB != nil {
		t.Fatalf("dispatch: %v %v", errA, errB)
	}
	e.clk.Set(maxTime(ma.ArriveAt, mb.ArriveAt).Add(time.Second))
	var wg sync.WaitGroup
	for _, pid := range []int64{a.pid, b.pid} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.s.Process(ctx, pid); err != nil {
				t.Errorf("process: %v", err)
			}
		}()
	}
	wg.Wait()
	e.processAll()
	if n := e.count(`SELECT count(*) FROM estate_tenures t JOIN estates es ON es.id=t.estate_id WHERE es.x=$1 AND es.y=$2 AND t.ended_at IS NULL`, x, y); n != 1 {
		t.Fatalf("%d open tenures, want 1", n)
	}
	won := 0
	for _, id := range []int64{ma.ID, mb.ID} {
		if e.missionStatus(id) == "stationed" {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("%d stationed missions, want 1", won)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
