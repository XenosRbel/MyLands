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
