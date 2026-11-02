package migrations_test

import (
	"testing"

	"realmforge/server/internal/testutil"
)

// 0013 (ML-M01, P-020): old cities default to field level 5 and 43 cells; the columns reject impossible values.
func TestCityFieldColumns(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "cf1")
	city := mustID(t, db, `INSERT INTO cities(world_id,player_id,name,x,y,resources,population,econ_updated_at)
		VALUES ($1,$2,'c',1,1,'{}',0,now()) RETURNING id`, s.world, s.player)
	var level, cells, science int
	if err := db.QueryRow(ctx, `SELECT field_level, field_cells, science_cells FROM cities WHERE id=$1`, city).Scan(&level, &cells, &science); err != nil {
		t.Fatal(err)
	}
	if level != 5 || cells != 43 || science != 0 {
		t.Fatalf("defaults %d/%d/%d, want 5/43/0", level, cells, science)
	}
	wantCode(t, "23514", db, `UPDATE cities SET field_level=0 WHERE id=$1`, city)
	wantCode(t, "23514", db, `UPDATE cities SET field_cells=0 WHERE id=$1`, city)
	wantCode(t, "23514", db, `UPDATE cities SET science_cells=-1 WHERE id=$1`, city)
}

// 0014 (ML-M01, P-021): a soft-deleted city frees its tile, the capital cannot be soft-deleted.
func TestCityDeletedAtFreesTileAndProtectsCapital(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "cd1")
	ins := `INSERT INTO cities(world_id,player_id,name,x,y,is_capital,resources,population,econ_updated_at)
		VALUES ($1,$2,'c',$3,$4,$5,'{}',0,now()) RETURNING id`
	capital := mustID(t, db, ins, s.world, s.player, 1, 1, true)
	city := mustID(t, db, ins, s.world, s.player, 2, 2, false)
	wantCode(t, "23505", db, `INSERT INTO cities(world_id,player_id,name,x,y,resources,population,econ_updated_at)
		VALUES ($1,$2,'dup',2,2,'{}',0,now())`, s.world, s.player) // two live cities on one tile
	wantCode(t, "23514", db, `UPDATE cities SET deleted_at=now() WHERE id=$1`, capital)
	mustExec(t, db, `UPDATE cities SET deleted_at=now() WHERE id=$1`, city)
	mustID(t, db, ins, s.world, s.player, 2, 2, false) // the freed tile takes a new city
}
