package rules

import (
	"testing"
	"time"

	"realmforge/server/internal/pack"
)

var t0 = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

const eightDays = 691200

// P-068: linear wear, 100 points in decaySeconds divided by the world speed.
func TestDurabilityIsLinear(t *testing.T) {
	cases := []struct {
		name    string
		d0      int
		elapsed time.Duration
		speed   float64
		want    int
	}{
		{"nothing yet", 100, 0, 1, 100},
		{"one point is 6912 s", 100, 6912 * time.Second, 1, 99},
		{"just before one point", 100, 6911 * time.Second, 1, 100},
		{"half", 100, 4 * 24 * time.Hour, 1, 50},
		{"speed 2 doubles the wear", 100, 2 * 24 * time.Hour, 2, 50},
		{"from a lower start", 40, 24 * time.Hour, 1, 28}, // 12 points per day
		{"never below zero", 100, 30 * 24 * time.Hour, 1, 0},
	}
	for _, c := range cases {
		if got := Durability(c.d0, t0, t0.Add(c.elapsed), c.speed, eightDays); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	if got := Durability(70, t0, t0.Add(-time.Hour), 1, eightDays); got != 70 {
		t.Errorf("a clock step back must not heal or hurt: %d", got)
	}
}

// RuinAt is the first second at which the durability is zero.
func TestRuinAtIsTheFirstZeroSecond(t *testing.T) {
	for _, speed := range []float64{1, 2, 3, 7, 0.5, 60} {
		for _, d0 := range []int{1, 2, 33, 50, 99, 100} {
			at := RuinAt(d0, t0, speed, eightDays)
			if got := Durability(d0, t0, at, speed, eightDays); got != 0 {
				t.Errorf("speed %v d0 %d: durability %d at the ruin time", speed, d0, got)
			}
			if got := Durability(d0, t0, at.Add(-time.Second), speed, eightDays); got < 1 {
				t.Errorf("speed %v d0 %d: durability %d one second before the ruin", speed, d0, got)
			}
		}
	}
	if at := RuinAt(100, t0, 1, eightDays); !at.Equal(t0.Add(eightDays * time.Second)) {
		t.Errorf("a full building lasts 8 days: %v", at)
	}
}

// P-071: the repair costs the build cost times the missing share times repairPct.
func TestRepairPrice(t *testing.T) {
	cost := pack.Amounts{"gold": 1000, "wood": 333}
	got := RepairCost(cost, 40, 50) // missing 60 percent, half price: 30 percent
	if got["gold"] != 300 || got["wood"] != 100 {
		t.Errorf("cost %v", got)
	}
	if got := RepairCost(cost, 99, 50); got["gold"] != 5 || got["wood"] != 2 {
		t.Errorf("a small damage rounds up: %v", got)
	}
	if got := RepairCost(cost, 100, 50); len(got) != 0 {
		t.Errorf("an intact building needs no repair: %v", got)
	}
	if s := RepairSeconds(600, 40, 50); s != 180 {
		t.Errorf("seconds %d, want 180", s)
	}
	if s := RepairSeconds(10, 99, 50); s != 1 {
		t.Errorf("the repair takes at least one second: %d", s)
	}
}

// P-032, P-069: output = base × (100 + bonus) / 100 × durability / 100.
func TestVillageYield(t *testing.T) {
	cases := []struct {
		base       int64
		bonus, dur int
		want       int64
	}{
		{1000, 30, 100, 1300},
		{1000, 30, 50, 650},
		{1000, 0, 100, 1000},
		{3, 30, 100, 3}, // rounds down: 3.9
		{1000, 30, 0, 0},
	}
	for _, c := range cases {
		if got := VillageYield(c.base, c.bonus, c.dur); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}
