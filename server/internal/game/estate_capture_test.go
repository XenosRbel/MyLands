package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

// setupHeldEstate lets a occupy the nearest quarry with 5 spears and gives b a strong army.
func setupHeldEstate(t *testing.T, e *env, a, b player) (int, int, *game.Mission) {
	t.Helper()
	e.setUnits(a, map[string]int64{"spear": 20})
	e.setUnits(b, map[string]int64{"rider": 300})
	x, y := e.nearestEstate(a)
	m := e.occupyEstate(a, x, y)
	if st := e.missionStatus(m.ID); st != "stationed" {
		t.Fatalf("setup: garrison status %q", st)
	}
	return x, y, m
}

func (e *env) sendCapture(p player, x, y int) *game.Mission {
	e.t.Helper()
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: x, Y: y, Units: map[string]int64{"rider": 300}, Capture: true})
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out.(*game.Mission)
}

func (e *env) estateID(x, y int) int64 {
	e.t.Helper()
	var id int64
	if err := e.s.DB.QueryRow(ctx, `SELECT id FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active'`, e.world, x, y).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) missionResult(id int64, key string) string {
	e.t.Helper()
	var v string
	e.s.DB.QueryRow(ctx, `SELECT coalesce(result->>$2,'') FROM missions WHERE id=$1`, id, key).Scan(&v)
	return v
}

// ML-M02 slice 7 (Attack_Capture): a won attack with capture takes the estate, moves the tenure and sends the defenders home.
func TestEstateCaptureMovesTenureAndEscapesDefenders(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7"), e.player("att7c")
	x, y, garrison := setupHeldEstate(t, e, a, b)
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if got := e.missionResult(m.ID, "captured"); got != "true" {
		t.Fatalf("captured %q (won %q, captureFailed %q)", got, e.missionResult(m.ID, "won"), e.missionResult(m.ID, "captureFailed"))
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, b.pid) != 1 {
		t.Fatal("the tile must belong to the attacker")
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='captured' AND ended_at IS NOT NULL`, a.pid) != 1 {
		t.Fatal("the old tenure must end with the reason captured")
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND ended_at IS NULL`, b.pid) != 1 {
		t.Fatal("the attacker must hold one open tenure")
	}
	if e.count(`SELECT count(*) FROM game_events ev JOIN estate_tenures t ON t.id=ev.ref_id WHERE ev.kind='estate_expire' AND ev.player_id=$1 AND ev.status='pending' AND t.ended_at IS NULL`, b.pid) != 1 {
		t.Fatal("the attacker needs a pending expiry event")
	}
	// The defeated garrison leaves through the escape route (P-046). Dead units come home at once, survivors would
	// travel and could not be recalled (see TestEstateExpiryEscapesGarrison).
	if got := e.missionResult(garrison.ID, "outcome"); got != "defeated" {
		t.Fatalf("defending garrison outcome %q, want defeated", got)
	}
	if st := e.missionStatus(garrison.ID); st == "stationed" {
		t.Fatal("a defeated garrison must not stay on the estate")
	}
	// the old owner expiry event is a no-op: only the new tenure expires the estate
	var expires time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE x=$1 AND y=$2`, x, y).Scan(&expires)
	e.clk.Set(expires.Add(time.Second))
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='expired'`, b.pid) != 1 || e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND end_reason='expired'`, a.pid) != 0 {
		t.Fatal("only the attacker tenure may expire")
	}
}

// ML-M02 slice 7: a defensive building blocks the capture, and the battle still happens.
func TestEstateCaptureRefusedWithDefensiveBuilding(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7d"), e.player("att7d")
	x, y, _ := setupHeldEstate(t, e, a, b)
	e.exec(`DELETE FROM estate_buildings WHERE estate_id=$1`, e.estateID(x, y))                                                       // the seeded start buildings would collide with the set-up
	e.exec(`INSERT INTO estate_buildings(estate_id, cell_index, building_id, level) VALUES ($1, 0, 'barracks', 1)`, e.estateID(x, y)) // barracks is defensive in the test pack
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if got := e.missionResult(m.ID, "captureFailed"); got != "defensive_buildings" {
		t.Fatalf("captureFailed %q (won %q)", got, e.missionResult(m.ID, "won"))
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, a.pid) != 1 {
		t.Fatal("the owner must keep the tile")
	}
	if e.count(`SELECT count(*) FROM estate_tenures WHERE player_id=$1 AND ended_at IS NULL`, a.pid) != 1 {
		t.Fatal("the owner tenure must stay open")
	}
}

// ML-M02 slice 7 (P-045): a capture lowers every estate building by one level; start buildings stay at level 1.
func TestEstateCaptureDamagesBuildings(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7b"), e.player("att7b")
	x, y, _ := setupHeldEstate(t, e, a, b)
	id := e.estateID(x, y)
	e.exec(`DELETE FROM estate_buildings WHERE estate_id=$1`, id) // the seeded start buildings would collide with the set-up
	e.exec(`INSERT INTO estate_buildings(estate_id, cell_index, building_id, level) VALUES ($1,0,'lumber',3), ($1,1,'farm',1), ($1,2,'hall',1)`, id)
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if got := e.missionResult(m.ID, "captured"); got != "true" {
		t.Fatalf("captured %q", got)
	}
	level := func(b string) int {
		return e.count(`SELECT coalesce((SELECT level FROM estate_buildings WHERE estate_id=$1 AND building_id=$2), 0)`, id, b)
	}
	if level("lumber") != 2 {
		t.Fatalf("lumber level %d, want 2", level("lumber"))
	}
	if level("farm") != 0 {
		t.Fatalf("a level-1 building must vanish, farm level %d", level("farm"))
	}
	if level("hall") != 1 {
		t.Fatalf("a start building never drops below 1, hall level %d", level("hall"))
	}
}

// ML-M02 slice 7: cities cannot be captured, a won attack with capture only plunders.
func TestCityCannotBeCaptured(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7c"), e.player("att7e")
	e.setUnits(b, map[string]int64{"rider": 300})
	ax, ay := e.location(a)
	m := e.mustCity(b, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: ax, Y: ay, Units: map[string]int64{"rider": 300}, Capture: true})
	}).(*game.Mission)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if e.count(`SELECT count(*) FROM cities WHERE id=$1 AND player_id=$2 AND deleted_at IS NULL`, a.city, a.pid) != 1 {
		t.Fatal("the city must stay with its owner")
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND city_id=$4 AND owner_player_id IS NULL`, e.world, ax, ay, a.city) != 1 {
		t.Fatal("the city tile must stay a city tile")
	}
	if got := e.missionResult(m.ID, "captured"); got == "true" {
		t.Fatal("a city must never be captured")
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// openTenureInvariant: the tile owner has exactly one open tenure and an unowned estate tile has none.
func (e *env) openTenureInvariant(x, y int) {
	e.t.Helper()
	var owner *int64
	e.s.DB.QueryRow(ctx, `SELECT owner_player_id FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&owner)
	open := e.count(`SELECT count(*) FROM estate_tenures t JOIN estates es ON es.id=t.estate_id WHERE es.world_id=$1 AND es.x=$2 AND es.y=$3 AND t.ended_at IS NULL`, e.world, x, y)
	if (owner == nil && open != 0) || (owner != nil && open != 1) {
		e.t.Fatalf("owner %v with %d open tenures", owner, open)
	}
	if owner != nil && e.count(`SELECT count(*) FROM estate_tenures t JOIN estates es ON es.id=t.estate_id WHERE es.x=$1 AND es.y=$2 AND t.ended_at IS NULL AND t.player_id=$3`, x, y, *owner) != 1 {
		e.t.Fatalf("the open tenure does not belong to the tile owner %d", *owner)
	}
}

// ML-M02 slice 7 race: the owner abandons while the capture battle runs; the tenure always follows the tile.
func TestConcurrentCaptureAndAbandon(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7r"), e.player("att7r")
	x, y, _ := setupHeldEstate(t, e, a, b)
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := e.s.Process(ctx, b.pid); err != nil {
			t.Errorf("process: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := e.pl(a, func(c game.PCtx) (any, error) { return nil, c.Abandon(x, y) }); err != nil && code(err) != "not_owner" {
			t.Errorf("abandon: %v", err)
		}
	}()
	wg.Wait()
	e.processAll()
	e.openTenureInvariant(x, y)
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// ML-M02 slice 7 race: the expiry of the owner and the capture arrive together.
func TestConcurrentCaptureAndExpiry(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own7x"), e.player("att7x")
	x, y, _ := setupHeldEstate(t, e, a, b)
	m := e.sendCapture(b, x, y)
	var expires time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE x=$1 AND y=$2`, x, y).Scan(&expires)
	e.exec(`UPDATE missions SET arrive_at=$2 WHERE id=$1`, m.ID, expires)
	e.exec(`UPDATE game_events SET due_at=$2 WHERE kind='mission_arrive' AND ref_id=$1`, m.ID, expires)
	e.clk.Set(expires.Add(time.Second))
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
	e.openTenureInvariant(x, y)
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

var _ = pack.Amounts{}
