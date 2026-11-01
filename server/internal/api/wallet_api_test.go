package api_test

import (
	"bytes"
	"fmt"
	"testing"
)

// ML-M16 over HTTP: idempotency key required, provider "mock" in every response, repeat confirm is stable.
func TestMockPaymentsHTTP(t *testing.T) {
	h := newHarness(t, "../pack/testdata/minimal.json")
	tok, _ := h.register("payer")
	h.join(tok, "Payer", "human")
	base := fmt.Sprintf("/api/v1/worlds/%d", h.world)
	if r := h.do("POST", base+"/payments", tok, map[string]string{"package": "mock_small"}, ""); r.Status != 400 || errCode(r) != "idempotency_key_required" {
		t.Fatalf("key required: %d %s", r.Status, r.Raw)
	}
	r1 := h.do("POST", base+"/payments", tok, map[string]string{"package": "mock_small"}, "pay-order-0001")
	if r1.Status != 200 || data(r1)["provider"] != "mock" || data(r1)["status"] != "created" {
		t.Fatalf("create: %d %s", r1.Status, r1.Raw)
	}
	r2 := h.do("POST", base+"/payments", tok, map[string]string{"package": "mock_small"}, "pay-order-0001")
	if !bytes.Equal(r1.Raw, r2.Raw) {
		t.Fatal("same key must replay the same response")
	}
	id := int64(data(r1)["id"].(float64))
	conf := fmt.Sprintf("%s/payments/%d/confirm", base, id)
	if r := h.do("POST", conf, tok, map[string]string{"token": "card-4242"}, "pay-conf-0001"); r.Status != 400 {
		t.Fatalf("non-test token: %d %s", r.Status, r.Raw)
	}
	c1 := h.do("POST", conf, tok, map[string]string{"token": "mock-confirm"}, "pay-conf-0002")
	c2 := h.do("POST", conf, tok, map[string]string{"token": "mock-confirm"}, "pay-conf-0003") // new key, same order
	if c1.Status != 200 || c2.Status != 200 || data(c1)["status"] != "confirmed" || data(c2)["status"] != "confirmed" || data(c2)["provider"] != "mock" {
		t.Fatalf("confirm: %s / %s", c1.Raw, c2.Raw)
	}
	w := h.do("GET", base+"/wallet", tok, nil, "")
	if data(w)["balance"].(float64) != 100 || data(w)["provider"] != "mock" {
		t.Fatalf("wallet: %s", w.Raw)
	}
	// Another account cannot confirm this order.
	tok2, _ := h.register("other")
	h.join(tok2, "Other", "human")
	if r := h.do("POST", conf, tok2, map[string]string{"token": "mock-confirm"}, "pay-conf-0004"); r.Status != 404 {
		t.Fatalf("foreign order: %d %s", r.Status, r.Raw)
	}
	// Services: minimal pack has no catalog, so an order is 404 and the catalog is empty.
	if r := h.do("POST", base+"/services/order", tok, map[string]any{"service": "x", "level": 1}, "svc-order-0001"); r.Status != 404 {
		t.Fatalf("unknown service: %d %s", r.Status, r.Raw)
	}
	if r := h.do("GET", base+"/services", tok, nil, ""); r.Status != 200 {
		t.Fatalf("services: %d %s", r.Status, r.Raw)
	}
}
