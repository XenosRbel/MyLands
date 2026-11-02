package rules

import (
	"errors"
	"testing"

	"realmforge/server/internal/pack"
)

// Layout values are the source numbers for WORLD W-02; the pack supplies them in production.
var testLayout = &pack.CityLayout{StartCells: 22, CapitalCells: 51, MaxByLevel: []int{22, 27, 33, 38, 43}, ExtraCities: 7}

func TestCityCells(t *testing.T) { // GAME_RULES R-CITY-5
	if CellsOnFounding(testLayout, false) != 22 || CellsOnFounding(testLayout, true) != 51 {
		t.Fatal("founding cells")
	}
	for lvl, want := range []int{22, 27, 33, 38, 43} {
		if got, ok := MaxCellsByLevel(testLayout, lvl+1); !ok || got != want {
			t.Fatalf("level %d: %d %v", lvl+1, got, ok)
		}
	}
	if _, ok := MaxCellsByLevel(testLayout, 6); ok {
		t.Fatal("level 6 must be outside the table")
	}
	if MaxCities(testLayout) != 8 {
		t.Fatal("capital + 7")
	}
}

func TestExpandCell(t *testing.T) {
	if _, err := ExpandCell(testLayout, 22, false); !errors.Is(err, ErrExpansionLocked) {
		t.Fatalf("locked: %v", err)
	}
	n := 22
	for n < 43 {
		var err error
		if n, err = ExpandCell(testLayout, n, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ExpandCell(testLayout, 43, true); !errors.Is(err, ErrCellsAtMaximum) {
		t.Fatalf("max: %v", err)
	}
}

func TestCityDeletionAndCapture(t *testing.T) {
	if _, err := PlanCityDeletion(true, nil); !errors.Is(err, ErrCapitalNotDeletable) {
		t.Fatal("capital must not be deletable")
	}
	esc, err := PlanCityDeletion(false, map[string]int64{"spear": 5, "wolf": 0})
	if err != nil || len(esc) != 1 || esc["spear"] != 5 {
		t.Fatalf("escape %v %v", esc, err)
	}
	if !errors.Is(CanBeCaptured(), ErrCityNotCapturable) {
		t.Fatal("cities cannot be captured")
	}
}

func TestFreeCell(t *testing.T) {
	if i, err := FreeCell(map[int]bool{0: true, 1: true}, 3); err != nil || i != 2 {
		t.Fatalf("%d %v", i, err)
	}
	if _, err := FreeCell(map[int]bool{0: true}, 1); !errors.Is(err, ErrNoFreeCell) {
		t.Fatal("full")
	}
}

func TestCityLevel(t *testing.T) { // GAME_RULES R-CITY-5, P-005, P-025
	l := *testLayout
	l.LevelBuilding = "city_hall"
	if got := CityLevel(&l, map[string]int{"city_hall": 3}); got != 3 {
		t.Fatalf("level %d", got)
	}
	if got := CityLevel(&l, map[string]int{"city_hall": 9}); got != 5 {
		t.Fatalf("clamp %d", got)
	}
	if got := CityLevel(&l, map[string]int{}); got != 0 {
		t.Fatalf("absent %d", got)
	}
	if got := CityLevel(testLayout, map[string]int{"city_hall": 3}); got != 0 {
		t.Fatalf("no levelBuilding %d", got)
	}
}

func TestCityCellsByLevelFieldAndScience(t *testing.T) { // P-007, P-025
	cases := []struct{ level, field, science, want int }{
		{0, 43, 0, 22},  // no central building: start cells
		{1, 43, 0, 22},  // level 1 row is 22..22
		{2, 43, 0, 27},  // row maximum of the level
		{3, 30, 0, 30},  // field cap below the level maximum
		{3, 30, 4, 34},  // science adds on top of the field cap
		{5, 43, 9, 43},  // never above 43
		{2, 25, 40, 43}, // science alone reaches 43
	}
	for _, c := range cases {
		if got := CityCells(testLayout, c.level, c.field, c.science); got != c.want {
			t.Fatalf("level %d field %d science %d: got %d want %d", c.level, c.field, c.science, got, c.want)
		}
	}
}

func TestCityHallUpgradeLimit(t *testing.T) { // P-008
	if err := CheckCityLevelUpgrade(3, 3); err != nil {
		t.Fatalf("level 3 on a level-3 field: %v", err)
	}
	if err := CheckCityLevelUpgrade(4, 3); !errors.Is(err, ErrCityLevelLimit) {
		t.Fatalf("level 4 on a level-3 field: %v", err)
	}
}

func TestFieldAt(t *testing.T) { // P-006, P-009
	l := *testLayout
	l.FieldLevelWeights = []int{20, 30, 25, 15, 10}
	counts := make([]int, 6)
	for x := 0; x < 90; x++ {
		for y := 0; y < 30; y++ {
			lvl, cells := FieldAt(&l, 7, x, y)
			if lvl2, cells2 := FieldAt(&l, 7, x, y); lvl2 != lvl || cells2 != cells {
				t.Fatal("not deterministic")
			}
			lo := l.StartCells
			if lvl > 1 {
				lo = l.MaxByLevel[lvl-2] + 1
			}
			if lvl < 1 || lvl > 5 || cells < lo || cells > l.MaxByLevel[lvl-1] {
				t.Fatalf("field (%d,%d): level %d cells %d", x, y, lvl, cells)
			}
			counts[lvl]++
		}
	}
	for lvl := 1; lvl <= 5; lvl++ { // 2700 fields: each weight within 5 points
		want := float64(l.FieldLevelWeights[lvl-1]) / 100
		got := float64(counts[lvl]) / 2700
		if got < want-0.05 || got > want+0.05 {
			t.Fatalf("level %d share %.3f want %.2f", lvl, got, want)
		}
	}
	if lvl, cells := FieldAt(testLayout, 7, 1, 1); lvl != len(testLayout.MaxByLevel) || cells != MaxExpandedCells(testLayout) {
		t.Fatalf("no weights must give the top row: %d %d", lvl, cells)
	}
}

func TestNearestCity(t *testing.T) { // P-018
	c := []CityRef{{ID: 5, X: 10, Y: 10}, {ID: 3, X: 12, Y: 10}, {ID: 9, X: 8, Y: 10, Capital: true}}
	got, ok := NearestCity(10, 12, c)
	if !ok || got.ID != 5 {
		t.Fatalf("nearest %v %v", got, ok)
	}
	got, _ = NearestCity(10, 10, []CityRef{{ID: 3, X: 12, Y: 10}, {ID: 9, X: 8, Y: 10, Capital: true}})
	if got.ID != 9 {
		t.Fatalf("tie must go to the capital, got %d", got.ID)
	}
	got, _ = NearestCity(10, 10, []CityRef{{ID: 7, X: 12, Y: 10}, {ID: 4, X: 8, Y: 10}})
	if got.ID != 4 {
		t.Fatalf("tie must go to the lower ID, got %d", got.ID)
	}
	if _, ok := NearestCity(0, 0, nil); ok {
		t.Fatal("no cities")
	}
}
