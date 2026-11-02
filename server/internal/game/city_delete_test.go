package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func deleteCity(e *env, p player, confirm bool) (*game.DeleteResult, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.DeleteCity(ci, confirm) })
	if err != nil {
		return nil, err
	}
	return out.(*game.DeleteResult), nil
}

// ML-M01 step 8: deleting a city sends the troops away, cancels its work and closes the row (P-015..P-024).
func TestDeleteCityEscapesTroopsAndClosesTheCity(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("del8")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 100000, "food": 100000, "gold": 100000, "gem": 7})
	e.setUnits(second, map[string]int64{"rider": 10})
	buildJob := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") }).(*game.Job)
	order := e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) { return c.PlaceOrder(ci, "wood", 100, "gold", 50) }).(*game.Order)
	e.exec(`INSERT INTO heroes(world_id, player_id, home_city_id, name, class_id) VALUES ($1,$2,$3,'Idle',$4)`, e.world, a.pid, second.city, "warrior")
	gemBefore := e.view(a).Resources["gem"]
	ridersBefore := e.view(a).City.Units["rider"]

	res, err := deleteCity(e, second, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.DestinationCityID != a.city || res.EscapeMissionID == nil {
		t.Fatalf("result %+v", res)
	}
	var kind, escape string
	var units map[string]int64
	var target int64
	e.s.DB.QueryRow(ctx, `SELECT kind, options->>'escape', units, target_city_id FROM missions WHERE id=$1`, *res.EscapeMissionID).Scan(&kind, &escape, &units, &target)
	if kind != "reinforce" || escape != "true" || units["rider"] != 10 || target != a.city {
		t.Fatalf("escape mission: %s %s %v %d", kind, escape, units, target)
	}
	if e.count(`SELECT count(*) FROM cities WHERE id=$1 AND deleted_at IS NOT NULL`, second.city) != 1 {
		t.Fatal("deleted_at not set")
	}
	if e.count(`SELECT count(*) FROM tiles WHERE city_id=$1`, second.city) != 0 {
		t.Fatal("the tile must be freed")
	}
	var js, os string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, buildJob.ID).Scan(&js)
	e.s.DB.QueryRow(ctx, `SELECT status FROM market_orders WHERE id=$1`, order.ID).Scan(&os)
	if js != "cancelled" || os != "cancelled" {
		t.Fatalf("job %q order %q", js, os)
	}
	if e.count(`SELECT count(*) FROM heroes WHERE home_city_id=$1`, a.city) != 1 {
		t.Fatal("the idle hero must move to the destination city")
	}
	if e.count(`SELECT count(*) FROM resource_ledger WHERE city_id=$1 AND reason='city_deleted'`, second.city) == 0 {
		t.Fatal("the lost stock must be in the ledger")
	}
	if got := e.view(a).Resources["gem"]; got != gemBefore+7 {
		t.Fatalf("premium stock must move to the destination: %d, want %d", got, gemBefore+7)
	}
	if _, err := e.city(second, func(c game.PCtx, ci *game.City) (any, error) { return nil, nil }); code(err) != "not_found" {
		t.Fatalf("a deleted city must be not_found: %v", err)
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if got := e.view(a).City.Units["rider"]; got != ridersBefore+10 {
		t.Fatalf("riders in the capital %d, want %d", got, ridersBefore+10)
	}
}

func TestDeleteCityRejections(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a, b := e.player("rej8"), e.player("att8")
	second := foundSecondCity(t, e, a)
	if _, err := deleteCity(e, a, true); code(err) != "capital_not_deletable" {
		t.Fatalf("capital: %v", err)
	}
	if _, err := deleteCity(e, second, false); code(err) != "confirm_required" {
		t.Fatalf("no confirm: %v", err)
	}
	// own mission from the city
	e.setUnits(second, map[string]int64{"rider": 5})
	bx, by := e.location(b)
	e.mustCity(second, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: bx, Y: by, Units: map[string]int64{"rider": 5}})
	})
	if _, err := deleteCity(e, second, true); code(err) != "city_has_missions" {
		t.Fatalf("open mission: %v", err)
	}
	// hostile attack arriving within 6 hours
	e.exec(`UPDATE missions SET status='done'`)
	e.setUnits(b, map[string]int64{"rider": 5})
	sx, sy := func() (int, int) {
		var x, y int
		e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, second.city).Scan(&x, &y)
		return x, y
	}()
	e.mustCity(b, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: sx, Y: sy, Units: map[string]int64{"rider": 5}})
	})
	if _, err := deleteCity(e, second, true); code(err) != "attack_incoming" {
		t.Fatalf("incoming attack: %v", err)
	}
	if e.count(`SELECT count(*) FROM cities WHERE id=$1 AND deleted_at IS NULL`, second.city) != 1 {
		t.Fatal("a refused deletion must leave the city alive")
	}
}

// ML-M01 step 8: foreign reinforcements stationed in the city go home (P-017).
func TestDeleteCityWithdrawsForeignReinforcements(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a, b := e.player("own8"), e.player("ally8")
	second := foundSecondCity(t, e, a)
	e.give(a, pack.Amounts{"gold": 100000})
	e.mustAlliance(a, "Order", "ORD")
	inv, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Invite("P_ally8") })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pl(b, func(c game.PCtx) (any, error) { return nil, c.RespondInvite(inv.(*game.Invite).ID, true) }); err != nil {
		t.Fatal(err)
	}
	e.setUnits(b, map[string]int64{"spear": 8})
	sx, sy := func() (int, int) {
		var x, y int
		e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, second.city).Scan(&x, &y)
		return x, y
	}()
	m := e.mustCity(b, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "reinforce", X: sx, Y: sy, Units: map[string]int64{"spear": 8}})
	}).(*game.Mission)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM missions WHERE id=$1`, m.ID).Scan(&st)
	if st != "stationed" {
		t.Fatalf("reinforcement status %q, want stationed", st)
	}
	if _, err := deleteCity(e, second, true); err != nil {
		t.Fatal(err)
	}
	e.s.DB.QueryRow(ctx, `SELECT status FROM missions WHERE id=$1`, m.ID).Scan(&st)
	if st != "returning" {
		t.Fatalf("foreign reinforcement status %q, want returning", st)
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	if got := e.view(b).City.Units["spear"]; got != 8 {
		t.Fatalf("spears back home: %d", got)
	}
}

// ML-M01 step 8 race: two deletions of one city, one wins.
func TestConcurrentDoubleDelete(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("dbl8")
	second := foundSecondCity(t, e, a)
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := deleteCity(e, second, true)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				okCount++
			case "not_found":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 {
		t.Fatalf("%d deletions succeeded, want 1", okCount)
	}
}

// ML-M01 step 8 race: builds racing a deletion never leave a queued job on the deleted city.
func TestConcurrentDeleteAndBuild(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("bld8")
	second := foundSecondCity(t, e, a)
	e.give(second, pack.Amounts{"wood": 1000000, "food": 1000000, "gold": 1000000})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.city(second, func(c game.PCtx, ci *game.City) (any, error) { return c.Build(ci, "lumber") })
			if c := code(err); c != "" && c != "not_found" && c != "queue_full" {
				t.Errorf("build: %v", err)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := deleteCity(e, second, true); err != nil {
			t.Errorf("delete: %v", err)
		}
	}()
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM jobs WHERE city_id=$1 AND status='queued'`, second.city); n != 0 {
		t.Fatalf("%d queued jobs on a deleted city", n)
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// ML-M01 step 8 race: an attack due while the city is deleted is either fought or turned back, never failed.
func TestConcurrentDeleteAndInboundArrival(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	att, def := e.player("att8r"), e.player("def8r")
	second := foundSecondCity(t, e, def)
	e.setUnits(att, map[string]int64{"rider": 20})
	sx, sy := func() (int, int) {
		var x, y int
		e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, second.city).Scan(&x, &y)
		return x, y
	}()
	m := e.mustCity(att, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: sx, Y: sy, Units: map[string]int64{"rider": 20}})
	}).(*game.Mission)
	// The attack is far beyond 6 hours only if the pack is slow; make it due now and delete at the same time.
	e.exec(`UPDATE missions SET arrive_at=$2 WHERE id=$1`, m.ID, e.clk.Now().Add(7*time.Hour))
	e.exec(`UPDATE game_events SET due_at=$2 WHERE kind='mission_arrive' AND ref_id=$1`, m.ID, e.clk.Now().Add(7*time.Hour))
	e.clk.Set(e.clk.Now().Add(7*time.Hour + time.Second))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := deleteCity(e, second, true); err != nil && code(err) != "not_found" && code(err) != "attack_incoming" {
			t.Errorf("delete: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		e.processAll()
	}()
	wg.Wait()
	e.clk.Advance(72 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// ML-M01 step 8 (found by the architect during ML-M02): the escape mission cannot be recalled (P-019).
func TestEscapeMissionCannotBeRecalled(t *testing.T) {
	e := newLayoutEnv(t, levelLayout())
	a := e.player("rcl8")
	second := foundSecondCity(t, e, a)
	e.setUnits(second, map[string]int64{"rider": 10})
	res, err := deleteCity(e, second, true)
	if err != nil || res.EscapeMissionID == nil {
		t.Fatalf("delete: %v %+v", err, res)
	}
	if _, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Recall(*res.EscapeMissionID) }); code(err) != "not_recallable" {
		t.Fatalf("an escape mission must not be recallable: %v", err)
	}
}
