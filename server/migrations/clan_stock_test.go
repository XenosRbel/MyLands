package migrations_test

import (
	"testing"

	"realmforge/server/internal/testutil"
)

// 0012 (ML-M08b): clan_stock is never negative, the ledger is append-only, a credit with the same ref is unique.
func TestClanStockConstraints(t *testing.T) {
	db := testutil.DB(t, "migrations")
	s := seedPlayer(t, db, "cs1")
	clan := newClan(t, db, s.world, "stock")
	mustExec(t, db, `INSERT INTO clan_stock(clan_id,resource_id,amount) VALUES ($1,'wood',5)`, clan)
	wantCode(t, "23514", db, `UPDATE clan_stock SET amount=-1 WHERE clan_id=$1`, clan)
	wantCode(t, "23514", db, `INSERT INTO clan_stock(clan_id,resource_id,amount) VALUES ($1,'gold',-1)`, clan)
	wantCode(t, "23503", db, `INSERT INTO clan_stock(clan_id,resource_id,amount) VALUES (0,'wood',1)`)
	ins := `INSERT INTO clan_stock_ledger(clan_id,resource_id,delta,reason,ref) VALUES ($1,'wood',$2,'plunder_burn','mission:1')`
	mustExec(t, db, ins, clan, 5)
	wantCode(t, "23505", db, ins, clan, 5) // same credit twice
	wantCode(t, "23514", db, ins, clan, 0)
	wantCode(t, "23001", db, `UPDATE clan_stock_ledger SET delta=1`)
	wantCode(t, "23001", db, `DELETE FROM clan_stock_ledger`)
	wantCode(t, "23001", db, `TRUNCATE clan_stock_ledger`)
	wantCode(t, "23503", db, `DELETE FROM clans WHERE id=$1`, clan)
}
