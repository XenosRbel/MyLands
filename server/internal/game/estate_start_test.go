package game_test

import "testing"

// ML-M02 slice 11b (PROPOSED P-079): an estate gets its start buildings when it appears, in the first cell slots.
func TestEstatesAppearWithTheirStartBuildings(t *testing.T) {
	e := newEstateEnv(t)
	quarries := e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND kind='quarry'`, e.world)
	if quarries == 0 {
		t.Fatal("setup: the dense fixture must hold a quarry")
	}
	if n := e.count(`SELECT count(*) FROM estate_buildings b JOIN estates s ON s.id=b.estate_id WHERE s.world_id=$1 AND s.kind='quarry' AND b.cell_index=0 AND b.building_id='hall' AND b.level=1`, e.world); n != quarries {
		t.Fatalf("%d quarries, %d with their hall", quarries, n)
	}
	if n := e.count(`SELECT count(*) FROM estate_buildings b JOIN estates s ON s.id=b.estate_id WHERE s.world_id=$1 AND s.kind <> 'quarry'`, e.world); n != 0 {
		t.Fatalf("%d buildings on estates without start buildings", n)
	}
}

// The server start repairs a world created before the rule, and a repeat changes nothing.
func TestBackfillOfStartBuildingsIsIdempotent(t *testing.T) {
	e := newEstateEnv(t)
	before := e.count(`SELECT count(*) FROM estate_buildings`)
	e.exec(`DELETE FROM estate_buildings`)
	for i := 0; i < 2; i++ {
		if err := e.s.BackfillEstateStartBuildings(ctx, e.world); err != nil {
			t.Fatal(err)
		}
		if n := e.count(`SELECT count(*) FROM estate_buildings`); n != before {
			t.Fatalf("run %d: %d building rows, want %d", i+1, n, before)
		}
	}
	e.exec(`UPDATE estate_buildings SET level=3`)
	if err := e.s.BackfillEstateStartBuildings(ctx, e.world); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM estate_buildings WHERE level=3`); n != before {
		t.Fatal("the backfill must not reset a building that was upgraded")
	}
}
