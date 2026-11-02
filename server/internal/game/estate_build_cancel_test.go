package game_test

import (
	"testing"
	"time"
)

// ML-M02 slice 11f: an order of an ownership period never outlives the period.
func TestAbandonCancelsTheEstateOrdersWithARefund(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ec1")
	x, y := heldEstate(t, e, a, "pit")
	e.give(a, map[string]int64{"wood": 500})
	before := e.view(a).Resources["wood"]
	job, err := buildEstate(e, a, x, y, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	paid := before - e.view(a).Resources["wood"]
	if err := e.abandon(a, x, y); err != nil {
		t.Fatal(err)
	}
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&st)
	if st != "cancelled" {
		t.Fatalf("job %s after the abandon", st)
	}
	if got := before - e.view(a).Resources["wood"]; got >= paid || got <= 0 {
		t.Fatalf("net cost %d after the refund, paid %d: the standard refund is missing", got, paid)
	}
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	if b, _ := e.estateCell(x, y, 0); b != "" {
		t.Fatalf("a cancelled order built %q", b)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// The attacker transaction cannot touch the old owner: an event tells the old owner to cancel.
func TestCaptureCancelsTheOrdersOfTheOldOwner(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("ec2"), e.player("ec2x")
	x, y, _ := setupHeldEstate(t, e, a, b)
	e.give(a, map[string]int64{"wood": 500, "food": 500})
	job, err := buildEstate(e, a, x, y, 0, "hall") // upgrade of the start hall
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE jobs SET finishes_at=$2 WHERE id=$1`, job.ID, e.clk.Now().Add(240*time.Hour)) // the order outlasts the march of the attacker
	e.exec(`UPDATE game_events SET due_at=$2 WHERE kind='job' AND ref_id=$1`, job.ID, e.clk.Now().Add(240*time.Hour))
	wood := e.view(a).Resources["wood"]
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	if e.count(`SELECT count(*) FROM tiles WHERE world_id=$1 AND x=$2 AND y=$3 AND owner_player_id=$4`, e.world, x, y, b.pid) != 1 {
		t.Fatal("setup: the attacker must hold the estate")
	}
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&st)
	if st != "cancelled" {
		t.Fatalf("the old owner job is %s", st)
	}
	if after := e.view(a).Resources["wood"]; after <= wood {
		t.Fatalf("wood %d -> %d: the refund is missing", wood, after)
	}
	e.give(b, map[string]int64{"wood": 500, "food": 500})
	if _, err := buildEstate(e, b, x, y, 0, "hall"); err != nil {
		t.Fatalf("the new owner builds on the cell at once: %v", err)
	}
	e.exec(`UPDATE game_events SET status='pending' WHERE kind='estate_lost'`) // a replay changes nothing
	e.processAll()
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
	var live string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE estate_cell=0 AND player_id=$1 ORDER BY id DESC LIMIT 1`, b.pid).Scan(&live)
	if live != "queued" {
		t.Fatalf("the replay cancelled the order of the new owner: %s", live)
	}
}

// Safety net: an order whose period is closed is cancelled at its end instead of building.
func TestOrderOfAClosedTenureIsCancelledAtItsEnd(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("ec3")
	x, y := heldEstate(t, e, a, "pit")
	job, err := buildEstate(e, a, x, y, 0, "lumber")
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE estate_tenures SET ended_at=now(), end_reason='abandoned' WHERE player_id=$1`, a.pid) // closed behind the back of the order
	e.clk.Advance(2 * time.Hour)
	e.processAll()
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&st)
	if st != "cancelled" {
		t.Fatalf("job %s", st)
	}
	if b, _ := e.estateCell(x, y, 0); b != "" {
		t.Fatalf("built %q on a closed tenure", b)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}
