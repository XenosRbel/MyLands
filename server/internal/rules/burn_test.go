package rules

import (
	"reflect"
	"testing"

	"realmforge/server/internal/pack"
)

// ML-M08 (SUPPLEMENT_PAGES S-35): a share of the plunder burns; fractions are floored.
func TestBurn(t *testing.T) {
	loot := pack.Amounts{"wood": 25, "gold": 9, "food": 0}
	got := Burn(loot, 10)
	if want := (pack.Amounts{"wood": 2}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if !reflect.DeepEqual(loot, pack.Amounts{"wood": 25, "gold": 9, "food": 0}) {
		t.Fatal("Burn must not change its input")
	}
	for _, pct := range []float64{0, -5} {
		if got := Burn(loot, pct); len(got) != 0 {
			t.Fatalf("pct %v burns %v", pct, got)
		}
	}
	if got := Burn(loot, 250); !reflect.DeepEqual(got, pack.Amounts{"wood": 25, "gold": 9}) {
		t.Fatalf("pct above 100 is clamped to 100: %v", got)
	}
	if got := Burn(nil, 10); len(got) != 0 {
		t.Fatalf("empty loot: %v", got)
	}
}

// loot + burn never exceeds stock minus protected, and burn is never negative.
func TestBurnWithinInvariants(t *testing.T) {
	stock := pack.Amounts{"wood": 100, "gold": 40, "food": 10}
	protected := map[string]int64{"wood": 20, "gold": 100}
	loot := pack.Amounts{"wood": 78, "gold": 0, "food": 10}
	got := BurnWithin(loot, 10, stock, protected)
	// wood: burn 7 but only 80-78=2 fits; gold: nothing looted; food: burn 1 but 10-10=0 fits.
	if want := (pack.Amounts{"wood": 2}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for r, b := range got {
		if b < 0 || loot[r]+b > max(0, stock[r]-protected[r]) {
			t.Fatalf("invariant broken for %s: loot %d burn %d", r, loot[r], b)
		}
	}
	small := BurnWithin(pack.Amounts{"wood": 10}, 10, stock, protected)
	if !reflect.DeepEqual(small, pack.Amounts{"wood": 1}) {
		t.Fatalf("burn that fits stays whole: %v", small)
	}
}
