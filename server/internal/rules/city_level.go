package rules

import (
	"errors"
	"hash/fnv"
	"math"

	"realmforge/server/internal/pack"
)

// City level and field rules (ML-M01). Every number is PROPOSED; see docs/modernization/PROPOSED_REGISTER.md.

var ErrCityLevelLimit = errors.New("city level is at the limit of its field")

// CityLevel is the level of the building named by LevelBuilding (P-005), clamped to the table size.
// It is 0 when the pack names no level building or the city has none.
func CityLevel(l *pack.CityLayout, buildings map[string]int) int {
	if l.LevelBuilding == "" || buildings[l.LevelBuilding] < 1 {
		return 0
	}
	return min(buildings[l.LevelBuilding], len(l.MaxByLevel))
}

// CityCells is the cell count of a non-capital city (P-007, P-025):
// min(maximum, min(maxByLevel[level], fieldCells) + scienceCells). Level 0 gives the start cells.
func CityCells(l *pack.CityLayout, level, fieldCells, scienceCells int) int {
	base := l.StartCells
	if m, ok := MaxCellsByLevel(l, level); ok {
		base = max(min(m, fieldCells), l.StartCells)
	}
	return min(MaxExpandedCells(l), base+scienceCells)
}

// CheckCityLevelUpgrade rejects a central building level above the level of its field (P-008).
func CheckCityLevelUpgrade(targetLevel, fieldLevel int) error {
	if targetLevel > fieldLevel {
		return ErrCityLevelLimit
	}
	return nil
}

// FieldAt derives the level and the cell limit of a map field from the world seed and the position
// (P-006, P-009). Without weights every field gets the top row. Cells are uniform inside the row.
func FieldAt(l *pack.CityLayout, seed int64, x, y int) (level, cells int) {
	total := 0
	for _, w := range l.FieldLevelWeights {
		total += w
	}
	if total <= 0 {
		return len(l.MaxByLevel), MaxExpandedCells(l)
	}
	h := fnv.New64a()
	for _, v := range []int64{seed, int64(x), int64(y)} {
		for i := 0; i < 8; i++ {
			h.Write([]byte{byte(v >> (8 * i))})
		}
	}
	sum := h.Sum64()
	roll := int(sum % uint64(total))
	level = len(l.FieldLevelWeights)
	for i, w := range l.FieldLevelWeights {
		if roll < w {
			level = i + 1
			break
		}
		roll -= w
	}
	level = min(level, len(l.MaxByLevel))
	lo := l.StartCells
	if level > 1 {
		lo = l.MaxByLevel[level-2] + 1
	}
	hi := l.MaxByLevel[level-1]
	return level, lo + int((sum>>32)%uint64(hi-lo+1))
}

// CityRef is a city position for NearestCity.
type CityRef struct {
	ID      int64
	X, Y    int
	Capital bool
}

// NearestCity picks the city closest to (x, y). Ties go to the capital, then to the lower ID (P-018).
func NearestCity(x, y int, cities []CityRef) (CityRef, bool) {
	var best CityRef
	bestD := math.Inf(1)
	found := false
	for _, c := range cities {
		d := Distance(x, y, c.X, c.Y)
		better := d < bestD
		if found && d == bestD {
			better = (c.Capital && !best.Capital) || (c.Capital == best.Capital && c.ID < best.ID)
		}
		if better {
			best, bestD, found = c, d, true
		}
	}
	return best, found
}
