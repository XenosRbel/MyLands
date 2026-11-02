package migrations_test

import (
	"testing"

	"realmforge/server/internal/testutil"
)

// 0015 (ML-M02): estates keep one live estate per tile, one open tenure per estate and consistent end markers.
func TestEstateConstraints(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "est1")
	mustExec(t, db, `INSERT INTO tiles(world_id,x,y,terrain) VALUES ($1,5,5,'plains'),($1,6,6,'plains')`, s.world)
	ins := `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,$2,$3,'quarry',now(),now() + interval '30 days',now()) RETURNING id`
	est := mustID(t, db, ins, s.world, 5, 5)
	wantCode(t, "23505", db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,5,5,'adit',now(),now() + interval '1 day',now())`, s.world) // two live estates on one tile
	wantCode(t, "23503", db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,9,9,'adit',now(),now() + interval '1 day',now())`, s.world) // no such tile
	wantCode(t, "23514", db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,6,6,'Bad Kind',now(),now() + interval '1 day',now())`, s.world)
	wantCode(t, "23514", db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,6,6,'adit',now(),now() - interval '1 day',now())`, s.world) // expires before it spawns
	wantCode(t, "23514", db, `UPDATE estates SET status='ended' WHERE id=$1`, est) // ended needs ended_at
	wantCode(t, "23514", db, `UPDATE estates SET ended_at=now() WHERE id=$1`, est)
	wantCode(t, "23514", db, `UPDATE estates SET renewals=-1 WHERE id=$1`, est)
	wantCode(t, "23514", db, `UPDATE estates SET stock='[]' WHERE id=$1`, est)
	wantCode(t, "23514", db, `UPDATE estates SET tunnel_state='opening' WHERE id=$1`, est) // a transition needs its time
	mustExec(t, db, `UPDATE estates SET tunnel_state='closed' WHERE id=$1`, est)
	mustExec(t, db, `UPDATE estates SET status='ended', ended_at=now() WHERE id=$1`, est)
	mustID(t, db, ins, s.world, 5, 5) // an ended estate frees the tile

	// tenures
	est2 := mustID(t, db, ins, s.world, 6, 6)
	tin := `INSERT INTO estate_tenures(estate_id,player_id,started_at) VALUES ($1,$2,now()) RETURNING id`
	ten := mustID(t, db, tin, est2, s.player)
	wantCode(t, "23505", db, `INSERT INTO estate_tenures(estate_id,player_id,started_at) VALUES ($1,$2,now())`, est2, s.player) // second open tenure
	wantCode(t, "23514", db, `UPDATE estate_tenures SET ended_at=now() WHERE id=$1`, ten)                                       // an end needs a reason
	wantCode(t, "23514", db, `UPDATE estate_tenures SET end_reason='captured' WHERE id=$1`, ten)
	wantCode(t, "23514", db, `UPDATE estate_tenures SET ended_at=now(), end_reason='lost' WHERE id=$1`, ten)
	mustExec(t, db, `UPDATE estate_tenures SET ended_at=now(), end_reason='captured' WHERE id=$1`, ten)
	mustID(t, db, tin, est2, s.player) // a new tenure after the previous one ended

	// discoveries
	mustExec(t, db, `INSERT INTO estate_discoveries(estate_id,player_id) VALUES ($1,$2)`, est2, s.player)
	wantCode(t, "23505", db, `INSERT INTO estate_discoveries(estate_id,player_id) VALUES ($1,$2)`, est2, s.player)
	wantCode(t, "23503", db, `INSERT INTO estate_discoveries(estate_id,player_id) VALUES (0,$1)`, s.player)
}

// 0016 (ML-M02): one building per estate cell, level at least 1.
func TestEstateBuildingConstraints(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "eb1")
	mustExec(t, db, `INSERT INTO tiles(world_id,x,y,terrain) VALUES ($1,7,7,'plains')`, s.world)
	est := mustID(t, db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,7,7,'pit',now(),now() + interval '30 days',now()) RETURNING id`, s.world)
	mustExec(t, db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES ($1,0,'mine_stone',1)`, est)
	wantCode(t, "23505", db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES ($1,0,'mine_iron',1)`, est)
	wantCode(t, "23514", db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES ($1,1,'mine_iron',0)`, est)
	wantCode(t, "23514", db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES ($1,-1,'mine_iron',1)`, est)
	wantCode(t, "23514", db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES ($1,1,'Bad Id',1)`, est)
	wantCode(t, "23503", db, `INSERT INTO estate_buildings(estate_id,cell_index,building_id,level) VALUES (0,0,'mine_iron',1)`)
}

// 0017 (D-23, D-24): the game credits pearls for estates and Ruins; only credits may use those reasons.
func TestPremiumLedgerPlayReasons(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "pl1")
	w := newWallet(t, db, s)
	ins := `INSERT INTO premium_ledger(wallet_id,delta,reason,ref) VALUES ($1,$2,$3,$4)`
	mustExec(t, db, ins, w, 10, "estate_yield", "estate:1:a")
	mustExec(t, db, ins, w, 100, "ruin_reward", "mission:9")
	wantCode(t, "23505", db, ins, w, 10, "estate_yield", "estate:1:a") // the same credit twice
	wantCode(t, "23514", db, ins, w, -1, "estate_yield", "estate:1:b") // a credit reason cannot spend
	wantCode(t, "23514", db, ins, w, -5, "ruin_reward", "mission:10")
	wantCode(t, "23514", db, ins, w, 5, "bonus", "x") // an unknown reason
	mustExec(t, db, ins, w, -50, "service_spend", "estate:1:renew:1")
	var bal int64
	if err := db.QueryRow(ctx, `SELECT balance FROM premium_wallets WHERE id=$1`, w).Scan(&bal); err != nil || bal != 60 {
		t.Fatalf("balance %d %v, want 60", bal, err)
	}
}

// 0021 (ML-M02 slice 14): one building per village cell, durability range, village jobs hold no city cell.
func TestVillageConstraints(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "vil1")
	city := newCity(t, db, s, 2, `{}`)
	ins := `INSERT INTO village_buildings(city_id,village,cell,building_id,level) VALUES ($1,$2,$3,$4,1)`
	mustExec(t, db, ins, city, 0, 0, "samwill")
	wantCode(t, "23505", db, ins, city, 0, 0, "mine_stone") // one building per cell
	mustExec(t, db, ins, city, 1, 0, "samwill")             // the same cell index in another village is free
	wantCode(t, "23514", db, ins, city, -1, 0, "samwill")
	wantCode(t, "23514", db, ins, city, 0, 1, "Bad Id")
	wantCode(t, "23514", db, `UPDATE village_buildings SET durability=0 WHERE city_id=$1`, city) // 0 = no row
	wantCode(t, "23514", db, `UPDATE village_buildings SET durability=101 WHERE city_id=$1`, city)
	wantCode(t, "23514", db, `UPDATE village_buildings SET level=0 WHERE city_id=$1`, city)
	wantCode(t, "23503", db, ins, 0, 0, 2, "samwill") // no such city

	job := `INSERT INTO jobs(world_id,player_id,city_id,kind,item_id,level,cost,starts_at,finishes_at,village,village_cell,cell_index,repair)
		VALUES ($1,$2,$3,$4,'samwill',1,'{}',now(),now()+interval '1 hour',$5,$6,$7,$8)`
	mustExec(t, db, job, s.world, s.player, city, "build", 0, 3, nil, false)
	wantCode(t, "23505", db, job, s.world, s.player, city, "build", 0, 3, nil, false) // the village cell is reserved
	mustExec(t, db, job, s.world, s.player, city, "build", 1, 3, nil, true)
	wantCode(t, "23514", db, job, s.world, s.player, city, "build", 2, nil, nil, false) // village without a cell
	wantCode(t, "23514", db, job, s.world, s.player, city, "build", 2, 1, 4, false)     // a village job holds no city cell
	wantCode(t, "23514", db, job, s.world, s.player, city, "research", 2, 1, nil, false)
	wantCode(t, "23514", db, job, s.world, s.player, city, "build", nil, nil, nil, true) // a repair needs a village
	mustExec(t, db, `UPDATE jobs SET status='cancelled' WHERE village=0`)
	mustExec(t, db, job, s.world, s.player, city, "build", 0, 3, nil, false) // a cancelled job frees the cell
}

// 0022 (ML-M02 slice 11): estate build orders belong to a tenure and hold one cell each.
func TestEstateJobConstraints(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "ej1")
	city := newCity(t, db, s, 3, `{}`)
	mustExec(t, db, `INSERT INTO tiles(world_id,x,y,terrain) VALUES ($1,8,8,'plains')`, s.world)
	est := mustID(t, db, `INSERT INTO estates(world_id,x,y,kind,spawned_at,expires_at,stock_updated_at)
		VALUES ($1,8,8,'pit',now(),now() + interval '30 days',now()) RETURNING id`, s.world)
	ten := mustID(t, db, `INSERT INTO estate_tenures(estate_id,player_id,started_at) VALUES ($1,$2,now()) RETURNING id`, est, s.player)

	job := `INSERT INTO jobs(world_id,player_id,city_id,kind,item_id,level,cost,starts_at,finishes_at,estate_tenure_id,estate_cell,cell_index,village,village_cell,repair)
		VALUES ($1,$2,$3,$4,'lumber',1,'{}',now(),now()+interval '1 hour',$5,$6,$7,$8,$9,$10)`
	args := func(kind string, tenure, cell, cityCell, village, villageCell any, repair bool) []any {
		return []any{s.world, s.player, city, kind, tenure, cell, cityCell, village, villageCell, repair}
	}
	mustExec(t, db, job, args("build", ten, 2, nil, nil, nil, false)...)
	wantCode(t, "23505", db, job, args("build", ten, 2, nil, nil, nil, false)...)   // the cell is reserved
	mustExec(t, db, job, args("build", ten, 3, nil, nil, nil, false)...)            // another cell is free
	wantCode(t, "23514", db, job, args("build", ten, nil, nil, nil, nil, false)...) // a tenure needs a cell
	wantCode(t, "23514", db, job, args("build", nil, 4, nil, nil, nil, false)...)   // a cell needs a tenure
	wantCode(t, "23514", db, job, args("research", ten, 5, nil, nil, nil, false)...)
	wantCode(t, "23514", db, job, args("build", ten, 5, 1, nil, nil, false)...)  // no city cell
	wantCode(t, "23514", db, job, args("build", ten, 5, nil, 0, 0, false)...)    // no village
	wantCode(t, "23514", db, job, args("build", ten, 5, nil, nil, nil, true)...) // no repair
	wantCode(t, "23503", db, job, args("build", 0, 5, nil, nil, nil, false)...)  // no such tenure

	mustExec(t, db, `UPDATE jobs SET status='cancelled' WHERE estate_cell=2`)
	mustExec(t, db, job, args("build", ten, 2, nil, nil, nil, false)...) // a cancelled order frees the cell
	mustExec(t, db, `UPDATE estate_tenures SET ended_at=now(), end_reason='abandoned' WHERE id=$1`, ten)
	ten2 := mustID(t, db, `INSERT INTO estate_tenures(estate_id,player_id,started_at) VALUES ($1,$2,now()) RETURNING id`, est, s.player)
	mustExec(t, db, job, args("build", ten2, 2, nil, nil, nil, false)...) // the next tenure never meets the old reservation
}
