package game_test

import (
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
)

func (e *env) fundWallet(p player, n int64) {
	e.t.Helper()
	e.exec(`INSERT INTO premium_wallets(account_id, world_id) VALUES ($1,$2) ON CONFLICT (account_id, world_id) DO NOTHING`, p.acc, e.world)
	e.exec(`INSERT INTO premium_ledger(wallet_id, delta, reason, ref) SELECT id, $3, 'admin_grant', 'fund:' || now()::text || random()::text FROM premium_wallets WHERE account_id=$1 AND world_id=$2`, p.acc, e.world, n)
}

func (e *env) walletBalance(p player) int64 {
	e.t.Helper()
	var b int64
	e.s.DB.QueryRow(ctx, `SELECT coalesce((SELECT balance FROM premium_wallets WHERE account_id=$1 AND world_id=$2), 0)`, p.acc, e.world).Scan(&b)
	return b
}

func (e *env) renew(p player, x, y int) (*game.RenewResult, error) {
	out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.RenewEstate(x, y) })
	if err != nil {
		return nil, err
	}
	return out.(*game.RenewResult), nil
}

// D-23: the Salt Lake produces pearls (10 per hour in the test pack) and collecting credits the wallet.
func TestLakeYieldCreditsTheWallet(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("lake10")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstateOf("lake", a)
	e.occupyEstate(a, x, y)
	e.clk.Advance(5 * time.Hour)
	if got := e.pending(a, x, y)["gem"]; got != 50 {
		t.Fatalf("pending pearls %d, want 50", got)
	}
	gemBefore := e.view(a).Resources["gem"]
	before := e.walletBalance(a)
	got, err := e.collect(a, x, y)
	if err != nil || got["gem"] != 50 {
		t.Fatalf("collect: %v %v", got, err)
	}
	if e.walletBalance(a) != before+50 {
		t.Fatalf("wallet %d, want %d", e.walletBalance(a), before+50)
	}
	if e.view(a).Resources["gem"] != gemBefore {
		t.Fatal("pearls must go to the wallet, not to the city stock")
	}
	if e.count(`SELECT count(*) FROM premium_ledger l JOIN premium_wallets w ON w.id=l.wallet_id WHERE w.account_id=$1 AND l.reason='estate_yield' AND l.delta=50`, a.acc) != 1 {
		t.Fatal("one estate_yield credit expected")
	}
	// nothing accrued yet: no ledger row (a zero delta is not allowed)
	if got, err := e.collect(a, x, y); err != nil || len(got) != 0 {
		t.Fatalf("empty collect: %v %v", got, err)
	}
}

// D-25 area: renewal costs 200, 400, 800 pearls and moves the expiry event.
func TestEstateRenewalPriceTiersAndExpiryEvent(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("rnw10")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	e.fundWallet(a, 1400)
	var first time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&first)
	for i, price := range []int64{200, 400, 800} {
		res, err := e.renew(a, x, y)
		if err != nil {
			t.Fatalf("renewal %d: %v", i+1, err)
		}
		if res.Price != price || res.Renewals != i+1 {
			t.Fatalf("renewal %d: %+v, want price %d", i+1, res, price)
		}
		if want := first.Add(time.Duration(30*(i+1)) * 24 * time.Hour); !res.ExpiresAt.Equal(want) {
			t.Fatalf("renewal %d: expires %v, want %v", i+1, res.ExpiresAt, want)
		}
	}
	if e.walletBalance(a) != 0 {
		t.Fatalf("balance %d, want 0", e.walletBalance(a))
	}
	if e.count(`SELECT count(*) FROM premium_ledger l JOIN premium_wallets w ON w.id=l.wallet_id WHERE w.account_id=$1 AND l.reason='service_spend' AND l.ref LIKE 'estate:%:renew:%'`, a.acc) != 3 {
		t.Fatal("three renewal debits expected")
	}
	if e.count(`SELECT count(*) FROM game_events ev JOIN estate_tenures t ON t.id=ev.ref_id JOIN estates es ON es.id=t.estate_id
		WHERE ev.kind='estate_expire' AND ev.status='pending' AND t.ended_at IS NULL AND es.x=$1 AND es.y=$2`, x, y) != 1 {
		t.Fatal("exactly one pending expiry event for the open tenure expected")
	}
	if e.count(`SELECT count(*) FROM game_events ev JOIN estate_tenures t ON t.id=ev.ref_id JOIN estates es ON es.id=t.estate_id
		WHERE ev.kind='estate_expire' AND ev.status='pending' AND t.ended_at IS NULL AND es.x=$1 AND es.y=$2 AND ev.due_at=es.expires_at`, x, y) != 1 {
		t.Fatal("the pending expiry event must be due at the new time")
	}
	// the old time passes without ending the estate; the new time ends it
	e.clk.Set(first.Add(time.Second))
	e.processAll()
	if e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='active'`, e.world, x, y) != 1 {
		t.Fatal("a renewed estate must outlive its first expiry time")
	}
	var last time.Time
	e.s.DB.QueryRow(ctx, `SELECT expires_at FROM estates WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&last)
	e.clk.Set(last.Add(time.Second))
	e.processAll()
	if e.count(`SELECT count(*) FROM estates WHERE world_id=$1 AND x=$2 AND y=$3 AND status='ended'`, e.world, x, y) != 1 {
		t.Fatal("the estate must end at the renewed time")
	}
	if n := e.failedEvents(); n != 0 {
		t.Fatalf("%d failed events", n)
	}
}

func TestEstateRenewalRejections(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("rj10"), e.player("rk10")
	e.setUnits(a, map[string]int64{"spear": 40})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	e.fundWallet(a, 100)
	if _, err := e.renew(a, x, y); code(err) != "insufficient_premium" {
		t.Fatalf("balance 100: %v", err)
	}
	if e.walletBalance(a) != 100 {
		t.Fatal("a refused renewal must not charge")
	}
	if _, err := e.renew(b, x, y); code(err) != "not_owner" {
		t.Fatalf("not the owner: %v", err)
	}
	e.setBuildings(a, map[string]int{"hall": 3}) // room for a second holding
	lx, ly := e.nearestEstateOf("lake", a)
	e.occupyEstate(a, lx, ly)
	e.fundWallet(a, 1000)
	if _, err := e.renew(a, lx, ly); code(err) != "not_renewable" {
		t.Fatalf("the Salt Lake cannot be renewed: %v", err)
	}
}

// A capture does not reset the renewal count: passing an estate between players cannot cheapen it.
func TestEstateRenewalCountSurvivesCapture(t *testing.T) {
	e := newEstateEnv(t)
	a, b := e.player("own10"), e.player("att10")
	x, y, _ := setupHeldEstate(t, e, a, b)
	e.fundWallet(a, 200)
	if _, err := e.renew(a, x, y); err != nil {
		t.Fatal(err)
	}
	e.view(b)
	e.setUnits(b, map[string]int64{"rider": 300})
	m := e.sendCapture(b, x, y)
	e.clk.Set(m.ArriveAt.Add(time.Second))
	e.processAll()
	e.fundWallet(b, 1000)
	res, err := e.renew(b, x, y)
	if err != nil || res.Price != 400 {
		t.Fatalf("the second renewal of the estate costs 400: %+v %v", res, err)
	}
}

// Race: two renewals with a balance for only one at the second price.
func TestConcurrentRenewalsChargeConsistently(t *testing.T) {
	e := newEstateEnv(t)
	a := e.player("rc10")
	e.setUnits(a, map[string]int64{"spear": 20})
	x, y := e.nearestEstate(a)
	e.occupyEstate(a, x, y)
	e.fundWallet(a, 500) // 200 + 400 = 600 would not fit
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.renew(a, x, y)
			mu.Lock()
			defer mu.Unlock()
			switch code(err) {
			case "":
				ok++
			case "insufficient_premium":
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	var renewals int
	e.s.DB.QueryRow(ctx, `SELECT renewals FROM estates WHERE world_id=$1 AND x=$2 AND y=$3`, e.world, x, y).Scan(&renewals)
	if ok != 1 || renewals != 1 || e.walletBalance(a) != 300 {
		t.Fatalf("%d renewals succeeded, estate counter %d, balance %d; want 1, 1, 300", ok, renewals, e.walletBalance(a))
	}
}
