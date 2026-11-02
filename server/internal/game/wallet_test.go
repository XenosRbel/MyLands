package game_test

import (
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// servicePack is minimal.json plus a priced service catalog (test fixture, not game data).
const servicesJSON = `[
 {"id":"boost","group":"boost","renewal":"upgrade_replaces","levels":[{"price":10,"durationSeconds":3600},{"price":25,"durationSeconds":7200}]},
 {"id":"boost_b","group":"boost","levels":[{"price":5,"durationSeconds":600}]},
 {"id":"rush","group":"instant","forbiddenUnderSiege":true,"levels":[{"price":5,"durationSeconds":600}]},
 {"id":"vac","group":"vacation","renewal":"upgrade_replaces","params":{"attackLockoutSeconds":21600},
  "levels":[{"price":20,"durationSeconds":86400,"cooldownMonths":1},{"price":50,"durationSeconds":172800,"cooldownMonths":6}]},
 {"id":"mystery","group":"mystery","proposed":true,"levels":[{"priceUnknown":true,"durationUnknown":true}]}
]`

func newWalletEnv(t *testing.T) *env {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var svc any
	if err := json.Unmarshal([]byte(servicesJSON), &svc); err != nil {
		t.Fatal(err)
	}
	m["services"] = svc
	m["params"].(map[string]any)["premiumResource"] = "gem"
	raw, _ = json.Marshal(m)
	p, err := pack.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	clk := platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s := game.New(testutil.DB(t, "game"), clk, testutil.Logger())
	wid, err := s.CreateWorld(ctx, "wallet", "Wallet", p, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, clk: clk, world: wid, p: p}
}

// credit funds the wallet through the mock payment flow (the only way a wallet gains pearls).
func (e *env) credit(p player, key, pkg string) *game.PaymentOrder {
	e.t.Helper()
	o := e.mustPl(p, func(c game.PCtx) (any, error) {
		o, err := c.CreatePayment(key, pkg)
		if err != nil {
			return nil, err
		}
		return c.ConfirmPayment(o.ID, game.MockTokenOK)
	}).(*game.PaymentOrder)
	return o
}

func (e *env) mustPl(p player, fn func(c game.PCtx) (any, error)) any {
	e.t.Helper()
	out, err := e.pl(p, fn)
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) order(p player, code string, level int) (*game.ServiceOrderResult, error) {
	out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.OrderService(code, level) })
	if err != nil {
		return nil, err
	}
	return out.(*game.ServiceOrderResult), nil
}

func (e *env) balance(p player) int64 {
	e.t.Helper()
	return e.mustPl(p, func(c game.PCtx) (any, error) { return c.Wallet() }).(*game.WalletView).Balance
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	ge, ok := game.AsError(err)
	if !ok || ge.Code != code {
		t.Fatalf("want error %q, got %v", code, err)
	}
}

func (e *env) audit() {
	e.t.Helper()
	var bad int
	if err := e.s.DB.QueryRow(ctx, `SELECT count(*) FROM premium_wallet_audit WHERE NOT consistent`).Scan(&bad); err != nil || bad != 0 {
		e.t.Fatalf("wallet audit: bad=%d err=%v", bad, err)
	}
}

// CS-T23: repeat order, upgrade, expiry, siege, unknown price.
func TestServiceRepeatOrderExtends(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	r1, err := e.order(p, "boost", 1)
	if err != nil || r1.Action != "created" || r1.Balance != 90 {
		t.Fatalf("first order: %+v %v", r1, err)
	}
	r2, err := e.order(p, "boost", 1)
	if err != nil || r2.Action != "extended" || r2.Instance.ID != r1.Instance.ID || r2.Balance != 80 {
		t.Fatalf("repeat order: %+v %v", r2, err)
	}
	if want := r1.Instance.ExpiresAt.Add(time.Hour); !r2.Instance.ExpiresAt.Equal(want) {
		t.Fatalf("expires %v want %v", r2.Instance.ExpiresAt, want)
	}
	e.audit()
}

func TestServiceWeakerLevelRefusedStrongerReplaces(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	if _, err := e.order(p, "boost", 2); err != nil {
		t.Fatal(err)
	}
	_, err := e.order(p, "boost", 1)
	wantCode(t, err, "weaker_level")
	if b := e.balance(p); b != 75 {
		t.Fatalf("refused order must not charge: %d", b)
	}
	// Upgrade from level 1 to 2 in another group state: expire first by buying level 1 on a fresh player.
	q := e.player("user_b")
	e.credit(q, "key-credit-2", "mock_small")
	r1, _ := e.order(q, "boost", 1)
	r2, err := e.order(q, "boost", 2)
	if err != nil || r2.Action != "upgraded" || r2.Instance.ID == r1.Instance.ID {
		t.Fatalf("upgrade: %+v %v", r2, err)
	}
	var status string
	var active int
	e.s.DB.QueryRow(ctx, `SELECT status FROM service_instances WHERE id=$1`, r1.Instance.ID).Scan(&status)
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM service_instances WHERE player_id=$1 AND service_group='boost' AND status='active'`, q.pid).Scan(&active)
	if status != "replaced" || active != 1 {
		t.Fatalf("old=%s active=%d", status, active)
	}
	// The cancelled instance never expires into the new one.
	e.clk.Advance(90 * time.Minute)
	e.mustPl(q, func(c game.PCtx) (any, error) { return nil, nil })
	e.s.DB.QueryRow(ctx, `SELECT status FROM service_instances WHERE id=$1`, r1.Instance.ID).Scan(&status)
	if status != "replaced" {
		t.Fatalf("replaced instance changed to %s", status)
	}
	e.audit()
}

func TestServiceGroupBusyAndUnknownPrice(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	if _, err := e.order(p, "boost", 1); err != nil {
		t.Fatal(err)
	}
	_, err := e.order(p, "boost_b", 1)
	wantCode(t, err, "service_group_busy")
	_, err = e.order(p, "mystery", 1)
	wantCode(t, err, "price_unknown")
	_, err = e.order(p, "nope", 1)
	wantCode(t, err, "not_found")
	_, err = e.order(p, "boost", 3)
	wantCode(t, err, "invalid_request")
	if b := e.balance(p); b != 90 {
		t.Fatalf("balance %d", b)
	}
}

func TestServiceInsufficientPearls(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	_, err := e.order(p, "boost", 1)
	wantCode(t, err, "insufficient_premium")
	var n int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM service_instances`).Scan(&n)
	if n != 0 {
		t.Fatal("instance created without payment")
	}
}

func TestServiceExpiryIsEventDriven(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	r, _ := e.order(p, "boost", 1)
	e.clk.Advance(30 * time.Minute)
	e.mustPl(p, func(c game.PCtx) (any, error) { return nil, nil })
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM service_instances WHERE id=$1`, r.Instance.ID).Scan(&st)
	if st != "active" {
		t.Fatalf("early status %s", st)
	}
	e.clk.Advance(31 * time.Minute)
	e.mustPl(p, func(c game.PCtx) (any, error) { return nil, nil })
	var ended time.Time
	e.s.DB.QueryRow(ctx, `SELECT status, ended_at FROM service_instances WHERE id=$1`, r.Instance.ID).Scan(&st, &ended)
	if st != "expired" || !ended.Equal(r.Instance.ExpiresAt) {
		t.Fatalf("status %s ended %v", st, ended)
	}
	// Settling again changes nothing; the event ran once.
	e.mustPl(p, func(c game.PCtx) (any, error) { return nil, nil })
	var done int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM game_events WHERE kind='service_expire' AND status='done'`).Scan(&done)
	if done != 1 {
		t.Fatalf("done events %d", done)
	}
	// After expiry the service can be bought again.
	if r2, err := e.order(p, "boost", 1); err != nil || r2.Action != "created" {
		t.Fatalf("reorder: %+v %v", r2, err)
	}
}

func TestServiceExtensionMovesExpiryEvent(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	r, _ := e.order(p, "boost", 1)
	e.order(p, "boost", 1)
	e.clk.Advance(90 * time.Minute) // past the first expiry, before the extended one
	e.mustPl(p, func(c game.PCtx) (any, error) { return nil, nil })
	var st string
	e.s.DB.QueryRow(ctx, `SELECT status FROM service_instances WHERE id=$1`, r.Instance.ID).Scan(&st)
	if st != "active" {
		t.Fatalf("extended instance expired early: %s", st)
	}
}

// attack inserts an open attack mission on target (test setup only).
func (e *env) attack(from, target player, status string, arriveIn time.Duration) {
	e.t.Helper()
	var x, y int
	e.s.DB.QueryRow(ctx, `SELECT x, y FROM cities WHERE id=$1`, target.city).Scan(&x, &y)
	e.exec(`INSERT INTO missions(world_id, player_id, from_city_id, kind, target_x, target_y, depart_at, arrive_at, status)
		VALUES ($1,$2,$3,'attack',$4,$5,$6,$7,$8)`, e.world, from.pid, from.city, x, y, e.clk.Now(), e.clk.Now().Add(arriveIn), status)
}

func TestServiceForbiddenUnderSiege(t *testing.T) {
	e := newWalletEnv(t)
	a, b := e.player("user_a"), e.player("user_b")
	e.credit(b, "key-credit-1", "mock_small")
	if _, err := e.order(b, "rush", 1); err != nil {
		t.Fatalf("no siege: %v", err)
	}
	c := e.player("user_c")
	e.credit(c, "key-credit-3", "mock_small")
	e.attack(a, c, "outbound", 2*time.Hour)
	_, err := e.order(c, "rush", 1)
	wantCode(t, err, "service_forbidden_under_siege")
	if e.balance(c) != 100 {
		t.Fatal("refused order charged")
	}
	if _, err := e.order(c, "boost", 1); err != nil {
		t.Fatalf("non-instant service must stay allowed: %v", err)
	}
}

func TestVacationLockoutAndCooldown(t *testing.T) {
	e := newWalletEnv(t)
	a, b := e.player("user_a"), e.player("user_b")
	e.credit(b, "key-credit-1", "mock_medium")
	e.attack(a, b, "outbound", 5*time.Hour) // arrives inside the 6 h window
	_, err := e.order(b, "vac", 1)
	wantCode(t, err, "attack_lockout")
	e.exec(`DELETE FROM missions`)
	e.attack(a, b, "outbound", 10*time.Hour) // outside the window
	r, err := e.order(b, "vac", 1)
	if err != nil {
		t.Fatalf("outside lockout: %v", err)
	}
	// Level 1 ends after one day; cooldown 1 month blocks a new purchase.
	e.exec(`DELETE FROM missions`)
	e.clk.Advance(25 * time.Hour)
	e.mustPl(b, func(c game.PCtx) (any, error) { return nil, nil })
	_, err = e.order(b, "vac", 1)
	wantCode(t, err, "service_cooldown")
	e.clk.Advance(31 * 24 * time.Hour)
	if r2, err := e.order(b, "vac", 1); err != nil || r2.Instance.ID == r.Instance.ID {
		t.Fatalf("after cooldown: %+v %v", r2, err)
	}
}

func TestStrictPackServiceFlag(t *testing.T) {
	// forbiddenUnderSiege must be a boolean (strict parsing).
	raw, _ := os.ReadFile("../pack/testdata/minimal.json")
	var m map[string]any
	json.Unmarshal(raw, &m)
	m["params"].(map[string]any)["premiumResource"] = "gem"
	m["services"] = []any{map[string]any{"id": "x", "group": "g", "forbiddenUnderSiege": "yes", "levels": []any{map[string]any{"price": 1, "durationSeconds": 1}}}}
	raw, _ = json.Marshal(m)
	if _, err := pack.Parse(raw); err == nil {
		t.Fatal("non-boolean forbiddenUnderSiege accepted")
	}
}

// CS-T24: mock payments.
func TestPaymentIdempotencyAndMarking(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	create := func(key, pkg string) (*game.PaymentOrder, error) {
		out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.CreatePayment(key, pkg) })
		if err != nil {
			return nil, err
		}
		return out.(*game.PaymentOrder), nil
	}
	o1, err := create("key-order-01", "mock_small")
	if err != nil || o1.Provider != "mock" || o1.Currency != "MOCK" || o1.PriceMinor != 0 || o1.Status != "created" {
		t.Fatalf("%+v %v", o1, err)
	}
	o2, err := create("key-order-01", "mock_small")
	if err != nil || o2.ID != o1.ID {
		t.Fatalf("same key must return the same order: %+v %v", o2, err)
	}
	_, err = create("key-order-01", "mock_large")
	wantCode(t, err, "idempotency_key_reused")
	_, err = create("key-order-02", "gold_pile")
	wantCode(t, err, "invalid_request")
	_, err = create("short", "mock_small")
	wantCode(t, err, "invalid_request")
	var n int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM payment_orders`).Scan(&n)
	if n != 1 || e.balance(p) != 0 {
		t.Fatalf("orders=%d balance=%d: creating an order must not credit", n, e.balance(p))
	}
}

func TestPaymentConfirmOnceAndRepeat(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	o := e.mustPl(p, func(c game.PCtx) (any, error) { return c.CreatePayment("key-order-01", "mock_medium") }).(*game.PaymentOrder)
	confirm := func(tok string) (*game.PaymentOrder, error) {
		out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.ConfirmPayment(o.ID, tok) })
		if err != nil {
			return nil, err
		}
		return out.(*game.PaymentOrder), nil
	}
	_, err := confirm("real-card-token")
	wantCode(t, err, "invalid_request")
	if e.balance(p) != 0 {
		t.Fatal("bad token credited")
	}
	c1, err := confirm(game.MockTokenOK)
	if err != nil || c1.Status != "confirmed" || c1.Provider != "mock" || e.balance(p) != 500 {
		t.Fatalf("%+v %v bal=%d", c1, err, e.balance(p))
	}
	c2, err := confirm(game.MockTokenOK)
	if err != nil || *c2.ConfirmedAt != *c1.ConfirmedAt || c2.Status != "confirmed" || e.balance(p) != 500 {
		t.Fatalf("repeat: %+v %v bal=%d", c2, err, e.balance(p))
	}
	_, err = confirm(game.MockTokenDecline)
	wantCode(t, err, "payment_closed")
	var rows int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM premium_ledger WHERE reason='purchase'`).Scan(&rows)
	if rows != 1 {
		t.Fatalf("purchase rows %d", rows)
	}
	e.audit()
}

func TestPaymentRefusalLeavesWalletUnchanged(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	o := e.mustPl(p, func(c game.PCtx) (any, error) { return c.CreatePayment("key-order-01", "mock_small") }).(*game.PaymentOrder)
	for i := 0; i < 2; i++ { // the repeat returns the same failed result
		r := e.mustPl(p, func(c game.PCtx) (any, error) { return c.ConfirmPayment(o.ID, game.MockTokenDecline) }).(*game.PaymentOrder)
		if r.Status != "failed" || e.balance(p) != 0 {
			t.Fatalf("%+v bal=%d", r, e.balance(p))
		}
	}
	_, err := e.pl(p, func(c game.PCtx) (any, error) { return c.ConfirmPayment(o.ID, game.MockTokenOK) })
	wantCode(t, err, "payment_closed")
	if e.balance(p) != 0 {
		t.Fatal("failed order credited")
	}
}

func TestPaymentForeignOrderIs404(t *testing.T) {
	e := newWalletEnv(t)
	a, b := e.player("user_a"), e.player("user_b")
	o := e.mustPl(a, func(c game.PCtx) (any, error) { return c.CreatePayment("key-order-01", "mock_small") }).(*game.PaymentOrder)
	_, err := e.pl(b, func(c game.PCtx) (any, error) { return c.ConfirmPayment(o.ID, game.MockTokenOK) })
	wantCode(t, err, "not_found")
	if e.balance(a) != 0 || e.balance(b) != 0 {
		t.Fatal("foreign confirm credited")
	}
}

func TestPaymentConcurrentDoubleConfirm(t *testing.T) {
	e := newWalletEnv(t)
	p := e.player("user_a")
	o := e.mustPl(p, func(c game.PCtx) (any, error) { return c.CreatePayment("key-order-01", "mock_large") }).(*game.PaymentOrder)
	var wg sync.WaitGroup
	res := make([]*game.PaymentOrder, 8)
	errs := make([]error, 8)
	for i := range res {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := e.pl(p, func(c game.PCtx) (any, error) { return c.ConfirmPayment(o.ID, game.MockTokenOK) })
			errs[i] = err
			if err == nil {
				res[i] = out.(*game.PaymentOrder)
			}
		}()
	}
	wg.Wait()
	for i := range res {
		if errs[i] != nil || res[i].Status != "confirmed" {
			t.Fatalf("confirm %d: %+v %v", i, res[i], errs[i])
		}
	}
	if b := e.balance(p); b != 2000 {
		t.Fatalf("balance %d, want 2000 (credited once)", b)
	}
	e.audit()
}

func TestNoRealDebitServiceSpendOnlyFromWallet(t *testing.T) {
	// Buying a service moves pearls only in premium_ledger; city resources stay unchanged.
	e := newWalletEnv(t)
	p := e.player("user_a")
	e.credit(p, "key-credit-1", "mock_small")
	before := e.view(p).Resources
	if _, err := e.order(p, "boost", 1); err != nil {
		t.Fatal(err)
	}
	after := e.view(p).Resources
	for k, v := range before {
		if after[k] < v {
			t.Fatalf("resource %s decreased", k)
		}
	}
	var legacy int
	e.s.DB.QueryRow(ctx, `SELECT count(*) FROM resource_ledger WHERE reason LIKE 'service%' OR reason LIKE 'payment%'`).Scan(&legacy)
	if legacy != 0 {
		t.Fatal("pearl movement leaked into resource_ledger")
	}
}
