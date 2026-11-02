package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func (e *env) abandon(p player, x, y int) error {
	_, err := e.pl(p, func(c game.PCtx) (any, error) { return nil, c.Abandon(x, y) })
	return err
}

// ML-M02 slice 8: abandoning an estate sends the garrison away on an escape that cannot be recalled.
func TestAbandonEstateEscapeNotRecallable(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("ab8"), e.player("rb8")
	e.setUnits(a, map[string]int64{"spear": 20})
	e.setUnits(b, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	m := e.occupyEstate(a, x, y)
	if err := e.abandon(a, x, y); err != nil {
		t.Fatal(err)
	}
	if st := e.missionStatus(m.ID); st != "returning" {
		t.Fatalf("garrison status %q, want returning", st)
	}
	if got := e.missionResult(m.ID, "outcome"); got != "abandoned" {
		t.Fatalf("outcome %q, want abandoned", got)
	}
	if _, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Recall(m.ID) }); code(err) != "not_recallable" {
		t.Fatalf("an escape cannot be recalled: %v", err)
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id IS NULL`, e.world, x, y) != 1 {
		t.Fatal("the tile must be free")
	}
	if e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active'`, e.world, x, y) != 1 {
		t.Fatal("an abandoned estate stays live and can be taken again")
	}
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if got := e.view(a).City.Units["spear"]; got != 20 {
		t.Fatalf("spears home %d, want 20", got)
	}
	m2 := e.occupyEstate(b, x, y)
	if st := e.missionStatus(m2.ID); st != "stationed" {
		t.Fatalf("another player takes the free estate: %q", st)
	}
	e.openTenureInvariant(x, y)
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// ML-M02 slice 8 (P-054): abandoning is refused while the player has missions on their way to the estate.
func TestAbandonRefusedWithOutboundMissions(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ob8")
	e.setUnits(a, map[string]int64{"spear": 30})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	second, err := e.city(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "occupy", X: x, Y: y, Units: map[string]int64{"spear": 5}, Cargo: pack.Amounts{}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.abandon(a, x, y); code(err) != "estate_has_missions" {
		t.Fatalf("abandon with a mission under way: %v", err)
	}
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, a.pid) != 1 {
		t.Fatal("a refused abandon must keep the tile")
	}
	e.clk.Set(second.(*game.Mission).ArriveAt.Add(time.Second))
	e.processAll()
	if err := e.abandon(a, x, y); err != nil {
		t.Fatalf("abandon after the mission arrived: %v", err)
	}
}

// ML-M02 slice 8 race: recall and abandon of the same garrison never schedule two returns.
func TestConcurrentAbandonAndRecall(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("rc8")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	m := e.occupyEstate(a, x, y)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := e.abandon(a, x, y); err != nil {
			t.Errorf("abandon: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := e.pl(a, func(c game.PCtx) (any, error) { return c.Recall(m.ID) }); err != nil && code(err) != "not_recallable" {
			t.Errorf("recall: %v", err)
		}
	}()
	wg.Wait()
	if st := e.missionStatus(m.ID); st != "returning" {
		t.Fatalf("garrison status %q, want returning", st)
	}
	if n := e.count(`SELECT count(*) FROM game_events WHERE kind='mission_return' AND ref_id=$1`, m.ID); n != 1 {
		t.Fatalf("%d return events, want 1", n)
	}
	e.openTenureInvariant(x, y)
	e.clk.Advance(48 * time.Hour)
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}
