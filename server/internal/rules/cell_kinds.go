package rules

import "sort"

// CellKinds places deposit and dead cells on a plan of cells (ML-M01, PROPOSED P-058, P-059, P-060).
//
// The free cells are ranked by a hash of the world seed, a key (the city id; a village uses its own key) and the
// cell index. The kinds are walked in sorted order (dead, grain, iron, stone) and each takes the next ranked cells.
// A kind that finds no free cell loses its remaining units. Adding a later kind never moves an earlier one.
//
// occupied cells are never given a kind. pinned cells keep the kind they are pinned to (a deposit building stands
// there) and use one unit of that quota when the quota has any.
func CellKinds(seed, key int64, cells int, quotas map[string]int, occupied map[int]bool, pinned map[int]string) map[int]string {
	out := map[int]string{}
	left := map[string]int{}
	for k, n := range quotas {
		if n > 0 {
			left[k] = n
		}
	}
	for idx, kind := range pinned {
		if idx < 0 || idx >= cells {
			continue
		}
		out[idx] = kind
		if left[kind] > 0 {
			left[kind]--
		}
	}
	type ranked struct {
		idx  int
		hash uint64
	}
	free := make([]ranked, 0, cells)
	for i := 0; i < cells; i++ {
		if occupied[i] {
			continue
		}
		if _, taken := out[i]; taken {
			continue
		}
		free = append(free, ranked{i, estateHash(seed, int(key), i, "cellkind")})
	}
	sort.Slice(free, func(a, b int) bool {
		if free[a].hash != free[b].hash {
			return free[a].hash < free[b].hash
		}
		return free[a].idx < free[b].idx
	})
	kinds := make([]string, 0, len(left))
	for k := range left {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	pos := 0
	for _, k := range kinds {
		for n := left[k]; n > 0 && pos < len(free); n-- {
			out[free[pos].idx] = k
			pos++
		}
	}
	return out
}
