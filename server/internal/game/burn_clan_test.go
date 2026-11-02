package game_test

import (
	"strconv"
	"sync"
	"testing"
)

// ML-M08b: the burned plunder goes to the DEFENDER's clan warehouse. PROPOSED rule:
// "has a warehouse" = the clan owns at least one castle (see clanHasWarehouse).

func giveCastle(e *env, p player, key string) {
	e.t.Helper()
	var clan int64
	if err := e.s.DB.QueryRow(ctx, `SELECT alliance_id FROM players WHERE id=$1`, p.pid).Scan(&clan); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`INSERT INTO clan_castles(world_id,castle_key,clan_id,captured_at) VALUES ($1,$2,$3,now())`, e.world, key, clan)
}

func clanOf(e *env, p player) int64 {
	e.t.Helper()
	var clan int64
	if err := e.s.DB.QueryRow(ctx, `SELECT clan_id FROM clan_members WHERE player_id=$1`, p.pid).Scan(&clan); err != nil {
		e.t.Fatal(err)
	}
	return clan
}

// stockOf returns clan_stock per resource and checks it is never negative and equals the ledger sum.
func stockOf(t *testing.T, e *env, clan int64) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	rows, err := e.s.DB.Query(ctx, `SELECT resource_id, amount FROM clan_stock WHERE clan_id=$1`, clan)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r string
		var n int64
		if err := rows.Scan(&r, &n); err != nil {
			t.Fatal(err)
		}
		if n < 0 {
			t.Fatalf("%s: negative clan stock %d", r, n)
		}
		out[r] = n
	}
	rows.Close()
	for r, n := range out {
		var sum int64
		if err := e.s.DB.QueryRow(ctx, `SELECT COALESCE(sum(delta),0) FROM clan_stock_ledger WHERE clan_id=$1 AND resource_id=$2`, clan, r).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		if sum != n {
			t.Fatalf("%s: ledger sum %d != stock %d", r, sum, n)
		}
	}
	return out
}

func clanSetup(defClan, defCastle, attClan bool) func(e *env, a, d player) {
	return func(e *env, a, d player) {
		if defClan {
			e.mustAlliance(d, "DefClan", "DEF")
			if defCastle {
				giveCastle(e, d, "c-def")
			}
		}
		if attClan {
			e.mustAlliance(a, "AttClan", "ATT")
			giveCastle(e, a, "c-att")
		}
	}
}

func TestBurnCreditedToDefenderClanWarehouse(t *testing.T) {
	r := raidWith(t, 50, 10, clanSetup(true, true, true))
	if len(r.burned) == 0 {
		t.Fatal("expected a burn")
	}
	got := stockOf(t, r.e, clanOf(r.e, r.def))
	for res, b := range r.burned {
		if got[res] != b {
			t.Fatalf("%s: clan credit %d, defender burn %d", res, got[res], b)
		}
	}
	if len(got) != len(r.burned) {
		t.Fatalf("clan stock %v, burned %v", got, r.burned)
	}
	ref := "mission:" + strconv.FormatInt(r.mission.ID, 10)
	if n := r.e.count(`SELECT count(*) FROM clan_stock_ledger WHERE ref=$1 AND reason='plunder_burn' AND delta>0`, ref); n != len(r.burned) {
		t.Fatalf("clan ledger rows %d, want %d", n, len(r.burned))
	}
	// Defender debit == loot + burn, from the defender's own ledger.
	for res, b := range r.burned {
		var debit int64
		if err := r.e.s.DB.QueryRow(ctx, `SELECT -COALESCE(sum(en.amount),0) FROM resource_ledger l JOIN resource_ledger_entries en ON en.ledger_id=l.id
			WHERE l.ref=$1 AND l.player_id=$2 AND en.resource_id=$3`, ref, r.def.pid, res).Scan(&debit); err != nil {
			t.Fatal(err)
		}
		if debit != r.loot[res]+b {
			t.Fatalf("%s: defender debit %d, loot %d + burn %d", res, debit, r.loot[res], b)
		}
	}
}

func TestBurnToNowhereWithoutClanOrWarehouse(t *testing.T) {
	for name, setup := range map[string]func(*env, player, player){
		"no clan":      clanSetup(false, false, true),
		"no warehouse": clanSetup(true, false, true),
	} {
		r := raidWith(t, 50, 10, setup)
		if len(r.burned) == 0 {
			t.Fatalf("%s: expected a burn", name)
		}
		if n := r.e.count(`SELECT count(*) FROM clan_stock`) + r.e.count(`SELECT count(*) FROM clan_stock_ledger`); n != 0 {
			t.Fatalf("%s: %d clan stock rows, want 0 (the attacker clan must get nothing)", name, n)
		}
	}
}

func TestBurnReplayAndParallelProcessCreditOnce(t *testing.T) {
	r := raidWith(t, 50, 10, clanSetup(true, true, false))
	e, clan := r.e, clanOf(r.e, r.def)
	before := stockOf(t, e, clan)
	if len(before) == 0 {
		t.Fatal("expected a credit")
	}
	e.exec(`UPDATE game_events SET status='pending' WHERE kind='mission_arrive' AND ref_id=$1`, r.mission.ID)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.s.Process(ctx, r.def.pid); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	after := stockOf(t, e, clan)
	for res, n := range before {
		if after[res] != n {
			t.Fatalf("%s: replay changed clan stock %d -> %d", res, n, after[res])
		}
	}
}
