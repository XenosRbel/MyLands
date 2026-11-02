package game

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Mock payments. GAME_RULES R-PAY-8.
// There is no real payment provider and no outbound network call. Every response says
// provider "mock". An order is confirmed or declined only by a fixed test token.

const (
	mockProvider     = "mock"
	MockTokenOK      = "mock-confirm"
	MockTokenDecline = "mock-decline"
)

// mockPackages is a test fixture, not a price list: crystals credited per mock package.
// Price is always 0 MOCK. Values are PROPOSED test data and carry no game meaning.
var mockPackages = map[string]int64{"mock_small": 100, "mock_medium": 500, "mock_large": 2000}

// PaymentOrder is the API view of payment_orders.
type PaymentOrder struct {
	ID          int64      `json:"id"`
	Provider    string     `json:"provider"` // always "mock"
	Package     string     `json:"package"`
	Crystals    int64      `json:"crystals"`
	PriceMinor  int64      `json:"priceMinor"`
	Currency    string     `json:"currency"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	TestTokens  []string   `json:"testTokens,omitempty"` // only while the order is open
}

const orderCols = `o.id, o.provider, o.package_code, o.crystals, o.price_minor, o.currency, o.status, o.created_at, o.confirmed_at`

func scanOrder(r pgx.Row) (*PaymentOrder, error) {
	var o PaymentOrder
	if err := r.Scan(&o.ID, &o.Provider, &o.Package, &o.Crystals, &o.PriceMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.ConfirmedAt); err != nil {
		return nil, err
	}
	if o.Status == "created" || o.Status == "pending" {
		o.TestTokens = []string{MockTokenOK, MockTokenDecline}
	}
	return &o, nil
}

// CreatePayment opens a mock order. The same key and package return the same order;
// the same key with another package is refused.
func (c *pctx) CreatePayment(key, pkg string) (*PaymentOrder, error) {
	if len(key) < 8 || len(key) > 128 {
		return nil, invalid("idempotency key must be 8..128 characters")
	}
	crystals, ok := mockPackages[pkg]
	if !ok {
		return nil, invalid("unknown mock package %q", pkg)
	}
	wid, err := c.walletID()
	if err != nil {
		return nil, err
	}
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO payment_orders(wallet_id, idempotency_key, package_code, crystals, price_minor)
		VALUES ($1,$2,$3,$4,0) ON CONFLICT (wallet_id, idempotency_key) DO NOTHING`, wid, key, pkg, crystals); err != nil {
		return nil, err
	}
	o, err := scanOrder(c.tx.QueryRow(c.ctx, `SELECT `+orderCols+` FROM payment_orders o WHERE o.wallet_id=$1 AND o.idempotency_key=$2`, wid, key))
	if err != nil {
		return nil, err
	}
	if o.Package != pkg {
		return nil, rule("idempotency_key_reused", "the key belongs to an order for another package")
	}
	return o, nil
}

// ConfirmPayment settles an order with a test token. Confirming credits the wallet once.
// A repeat returns the same order. A decline token fails the order and leaves the wallet unchanged.
func (c *pctx) ConfirmPayment(id int64, token string) (*PaymentOrder, error) {
	if token != MockTokenOK && token != MockTokenDecline {
		return nil, invalid("a mock test token is required")
	}
	wid, err := c.walletID()
	if err != nil {
		return nil, err
	}
	load := func() (*PaymentOrder, error) {
		return scanOrder(c.tx.QueryRow(c.ctx, `SELECT `+orderCols+` FROM payment_orders o WHERE o.id=$1 AND o.wallet_id=$2`, id, wid))
	}
	o, err := load()
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("payment")
	}
	if err != nil {
		return nil, err
	}
	switch {
	case o.Status == "confirmed" && token == MockTokenOK, o.Status == "failed" && token == MockTokenDecline:
		return o, nil // repeat: same result, nothing credited
	case o.Status != "created" && o.Status != "pending":
		return nil, conflict("payment_closed", "payment %d is %s", id, o.Status)
	}
	if token == MockTokenDecline {
		if _, err := c.tx.Exec(c.ctx, `UPDATE payment_orders SET status='failed' WHERE id=$1 AND status IN ('created','pending')`, id); err != nil {
			return nil, err
		}
		return load()
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE payment_orders SET status='pending' WHERE id=$1 AND status='created'`, id); err != nil {
		return nil, err
	}
	// Guarded update: only the caller that moves pending -> confirmed credits the wallet.
	tag, err := c.tx.Exec(c.ctx, `UPDATE payment_orders SET status='confirmed' WHERE id=$1 AND status='pending'`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 1 {
		if _, err := c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref, payment_order_id) VALUES ($1,$2,'purchase',$3,$4)`,
			wid, o.Crystals, "order:"+itoa(id), id); err != nil {
			return nil, err
		}
	}
	return load()
}
