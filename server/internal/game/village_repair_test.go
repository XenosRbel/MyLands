package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func repairVillage(e *env, p player, village, cell int) (*game.Job, error) {
	out, err := e.city(p, func(c game.PCtx, ci *game.City) (any, error) { return c.RepairVillage(ci, village, cell) })
	if err != nil {
		return nil, err
	}
	return out.(*game.Job), nil
}

// damaged builds a village lumber and sets its durability (the gate stays open, so nothing else wears it).
func damaged(e *env, a player, durability int) {
	e.t.Helper()
	villageWithLumber(e, a)
	e.exec(`UPDATE village_buildings SET durability=$2 WHERE city_id=$1`, a.city, durability)
	e.touch(a)
}

// P-071: the repair costs the level cost × the missing share × repairPct and ends with 100 percent.
func TestRepairVillageBuilding(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr1")
	damaged(e, a, 40) // missing 60 percent, half price: 30 percent of 50 wood = 15; 30 s × 30 percent = 9 s
	e.give(a, pack.Amounts{"wood": 500})
	before := e.view(a).Resources["wood"]
	job, err := repairVillage(e, a, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !job.Repair || job.Village == nil || *job.Village != 0 || *job.VillageCell != 0 || job.Item != "lumber" || job.Level != 1 {
		t.Fatalf("job %+v", job)
	}
	if job.Cost["wood"] != 15 || job.FinishesAt.Sub(job.StartsAt) != 9*time.Second {
		t.Fatalf("cost %v, time %v, want wood 15 and 9 s", job.Cost, job.FinishesAt.Sub(job.StartsAt))
	}
	if got := before - e.view(a).Resources["wood"]; got < 14 || got > 16 {
		t.Fatalf("paid %d wood", got)
	}
	if c := e.view(a).Villages[0].Cells[0]; !c.Repairing || c.Durability != 40 {
		t.Fatalf("cell while repairing %+v", c)
	}
	e.clk.Advance(8 * time.Second)
	e.processAll()
	if d := e.durability(a, 0, 0); d != 40 {
		t.Fatalf("durability %d before the job ends", d)
	}
	e.clk.Advance(2 * time.Second)
	e.processAll()
	if c := e.view(a).Villages[0].Cells[0]; c.Durability != 100 || c.Repairing || c.Level != 1 {
		t.Fatalf("repaired cell %+v", c)
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

// The output follows the durability and is whole again after the repair (P-069).
func TestRepairRestoresTheOutput(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr2")
	villageWithLumber(e, a)
	full := e.view(a).Rates.Gross["wood"]
	e.exec(`UPDATE village_buildings SET durability=50 WHERE city_id=$1`, a.city)
	e.touch(a)
	half := e.view(a).Rates.Gross["wood"]
	if full-half < 71 || full-half > 72 { // 100 × 1.3 × 1.1 × 50 percent = 71.5
		t.Fatalf("rate at 50 percent: %.2f of %.2f", half, full)
	}
	if _, err := repairVillage(e, a, 0, 0); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if got := e.view(a).Rates.Gross["wood"]; got < full-0.01 || got > full+0.01 {
		t.Fatalf("rate after the repair %.2f, want %.2f", got, full)
	}
}

func TestRepairRefusals(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr3")
	if _, err := repairVillage(e, a, 0, 0); code(err) != "village_cell_empty" {
		t.Fatalf("empty cell: %v", err)
	}
	if _, err := repairVillage(e, a, 9, 0); code(err) != "village_out_of_range" {
		t.Fatalf("out of range: %v", err)
	}
	damaged(e, a, 100)
	if _, err := repairVillage(e, a, 0, 0); code(err) != "repair_not_needed" {
		t.Fatalf("intact building: %v", err)
	}
	e.exec(`UPDATE village_buildings SET durability=60 WHERE city_id=$1`, a.city)
	for _, st := range []string{"closed", "closing", "opening"} {
		e.exec(`UPDATE cities SET gate_state=$2, gate_changes_at=CASE WHEN $2 IN ('opening','closing') THEN now() + interval '1 hour' END WHERE id=$1`, a.city, st)
		if _, err := repairVillage(e, a, 0, 0); code(err) != "gate_not_open" {
			t.Fatalf("gate %s: %v", st, err)
		}
	}
	e.exec(`UPDATE cities SET gate_state='open', gate_changes_at=NULL WHERE id=$1`, a.city)
	e.exec(`UPDATE cities SET resources = jsonb_set(resources, '{wood}', '0') WHERE id=$1`, a.city)
	if _, err := repairVillage(e, a, 0, 0); code(err) != "insufficient_resources" {
		t.Fatalf("no wood: %v", err)
	}
	e.give(a, pack.Amounts{"wood": 500})
	if _, err := repairVillage(e, a, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := repairVillage(e, a, 0, 0); code(err) != "cell_occupied" {
		t.Fatalf("second repair on the cell: %v", err)
	}
	if _, err := buildVillage(e, a, 0, 0, "lumber"); code(err) != "cell_occupied" {
		t.Fatalf("an upgrade during the repair: %v", err)
	}
}

// Closing the gate cancels a repair with the standard refund, like any village order (P-033).
func TestClosingTheGateCancelsARepair(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr4")
	damaged(e, a, 40)
	job, err := repairVillage(e, a, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	e.closeGate(a)
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, job.ID).Scan(&st)
	if st != "cancelled" {
		t.Fatalf("repair job %s", st)
	}
	e.clk.Advance(time.Hour)
	e.processAll()
	if d := e.durability(a, 0, 0); d > 40 {
		t.Fatalf("a cancelled repair healed the building: %d", d)
	}
}

// Race: two repair orders on one cell queue exactly one job.
func TestConcurrentRepairs(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr5")
	damaged(e, a, 40)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repairVillage(e, a, 0, 0)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				ok++
			case "cell_occupied":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d repairs queued, want 1", ok)
	}
}

// The repair ends inside one long settle: the economy counts the whole output from the end of the job on.
func TestRepairEarnsFromTheEndOfItsJobInOneSettle(t *testing.T) {
	e := newVillageEnv(t, "")
	a := e.villagePlayer("vr6")
	villageWithLumber(e, a)
	city := e.view(a).Rates.Gross["wood"] - 100*1.3*1.1
	e.exec(`UPDATE village_buildings SET durability=50 WHERE city_id=$1`, a.city)
	e.give(a, pack.Amounts{"wood": 100})
	if _, err := repairVillage(e, a, 0, 0); err != nil {
		t.Fatal(err)
	}
	start := e.view(a).Resources["wood"]
	e.clk.Advance(3 * time.Hour) // one settle runs the job event and the rest
	got := float64(e.view(a).Resources["wood"] - start)
	if want := city*3 + 100*1.3*1.1*2.9; got < want-5 {
		t.Fatalf("wood earned %.0f in 3 hours, want at least %.0f: the repair was not counted after its job", got, want)
	}
}
