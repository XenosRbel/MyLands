package rules

import (
	"reflect"
	"testing"
)

var testQuotas = map[string]int{"stone": 1, "grain": 1, "iron": 1, "dead": 2}

func countKinds(m map[int]string) map[string]int {
	out := map[string]int{}
	for _, k := range m {
		out[k]++
	}
	return out
}

// P-058, P-059: a city gets exactly its quotas on distinct cells inside the plan.
func TestCellKindsExactQuotas(t *testing.T) {
	got := CellKinds(7, 42, 22, testQuotas, nil, nil)
	if !reflect.DeepEqual(countKinds(got), testQuotas) {
		t.Fatalf("counts %v, want %v", countKinds(got), testQuotas)
	}
	for idx := range got {
		if idx < 0 || idx >= 22 {
			t.Fatalf("cell %d outside the plan", idx)
		}
	}
}

func TestCellKindsDeterministicAndKeyed(t *testing.T) {
	a := CellKinds(7, 42, 22, testQuotas, nil, nil)
	b := CellKinds(7, 42, 22, testQuotas, nil, nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("not deterministic")
	}
	distinct := map[string]bool{}
	for key := int64(1); key <= 30; key++ {
		distinct[layoutKey(CellKinds(7, key, 22, testQuotas, nil, nil))] = true
	}
	if len(distinct) < 20 {
		t.Fatalf("only %d distinct layouts for 30 cities", len(distinct))
	}
	if reflect.DeepEqual(CellKinds(8, 42, 22, testQuotas, nil, nil), a) {
		t.Fatal("another seed must give another layout")
	}
}

func layoutKey(m map[int]string) string {
	out := make([]byte, 0, 64)
	for i := 0; i < 64; i++ {
		if k, ok := m[i]; ok {
			out = append(out, byte('0'+i/10), byte('0'+i%10), k[0])
		}
	}
	return string(out)
}

// Occupied cells are never given a kind. When the free cells run out, the kinds that come last in sorted
// order lose their units: dead, grain, iron, stone.
func TestCellKindsRespectOccupiedAndDropTheLastKinds(t *testing.T) {
	occupied := map[int]bool{}
	for i := 0; i < 18; i++ {
		occupied[i] = true // 4 free cells: 18..21
	}
	got := CellKinds(7, 42, 22, testQuotas, occupied, nil)
	if len(got) != 4 {
		t.Fatalf("%d cells for 4 free ones: %v", len(got), got)
	}
	for idx := range got {
		if occupied[idx] {
			t.Fatalf("occupied cell %d got a kind", idx)
		}
	}
	if c := countKinds(got); c["dead"] != 2 || c["grain"] != 1 || c["iron"] != 1 || c["stone"] != 0 {
		t.Fatalf("counts %v, want dead 2, grain 1, iron 1, no stone", c)
	}
}

// A cell pinned by a deposit building takes its kind and uses one unit of that quota (P-060).
func TestCellKindsPinnedCellsUseTheQuota(t *testing.T) {
	got := CellKinds(7, 42, 22, testQuotas, nil, map[int]string{7: "stone", 9: "gold"})
	if got[7] != "stone" || got[9] != "gold" {
		t.Fatalf("pinned cells %v", got)
	}
	c := countKinds(got)
	if c["stone"] != 1 || c["gold"] != 1 || c["dead"] != 2 || c["grain"] != 1 || c["iron"] != 1 {
		t.Fatalf("counts %v: stone must stay at 1 and gold has no quota", c)
	}
}

// Adding a later kind to the quotas does not move the cells of the earlier kinds.
func TestCellKindsEarlierKindsStayPut(t *testing.T) {
	two := CellKinds(7, 42, 22, map[string]int{"dead": 2}, nil, nil)
	more := CellKinds(7, 42, 22, testQuotas, nil, nil)
	for idx, k := range two {
		if more[idx] != k {
			t.Fatalf("dead cell %d moved: %q", idx, more[idx])
		}
	}
}

func TestCellKindsEmptyQuotas(t *testing.T) {
	if got := CellKinds(7, 42, 22, nil, nil, nil); len(got) != 0 {
		t.Fatalf("no quotas must give no kinds: %v", got)
	}
	if got := CellKinds(7, 42, 0, testQuotas, nil, nil); len(got) != 0 {
		t.Fatalf("no cells must give no kinds: %v", got)
	}
}
