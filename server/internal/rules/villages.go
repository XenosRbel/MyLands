package rules

import (
	"math"
	"time"

	"realmforge/server/internal/pack"
)

// Village rules (ML-M02, PROPOSED P-032, P-068, P-069, P-071). All functions are pure.

// decayLoss is the number of durability points lost after elapsed time: 100 points per decaySeconds / speed.
func decayLoss(elapsed time.Duration, speed float64, decaySeconds int64) int {
	if elapsed <= 0 || speed <= 0 || decaySeconds <= 0 {
		return 0
	}
	return int(math.Floor(elapsed.Seconds() * speed * 100 / float64(decaySeconds)))
}

// Durability is the real durability of a building that started to wear from d0 at since.
func Durability(d0 int, since, now time.Time, speed float64, decaySeconds int64) int {
	return max(0, d0-decayLoss(now.Sub(since), speed, decaySeconds))
}

// RuinAt is the first whole second after since at which Durability is zero.
func RuinAt(d0 int, since time.Time, speed float64, decaySeconds int64) time.Time {
	secs := int64(math.Ceil(float64(d0) * float64(decaySeconds) / (100 * speed)))
	secs = max(secs, 0)
	// Float rounding: step to the exact first second.
	for decayLoss(time.Duration(secs)*time.Second, speed, decaySeconds) < d0 {
		secs++
	}
	for secs > 0 && decayLoss(time.Duration(secs-1)*time.Second, speed, decaySeconds) >= d0 {
		secs--
	}
	return since.Add(time.Duration(secs) * time.Second)
}

// missingShare returns ceil(x × (100 − durability) × repairPct / 10000) for x ≥ 0.
func missingShare(x int64, durability, repairPct int) int64 {
	miss := int64(100 - min(max(durability, 0), 100))
	return (x*miss*int64(repairPct) + 9999) / 10000
}

// RepairCost is the price of a repair: the cost of the current level × the missing share × repairPct.
func RepairCost(levelCost pack.Amounts, durability, repairPct int) pack.Amounts {
	out := pack.Amounts{}
	for r, v := range levelCost {
		if n := missingShare(v, durability, repairPct); n > 0 {
			out[r] = n
		}
	}
	return out
}

// RepairSeconds is the repair time, at least one second (a job needs finishes_at > starts_at).
func RepairSeconds(levelSeconds int64, durability, repairPct int) int64 {
	return max(1, missingShare(levelSeconds, durability, repairPct))
}

// VillageFactor scales the output of a village building: (100 + bonus) / 100 × durability / 100 (P-032, P-069).
func VillageFactor(bonusPct, durability int) float64 {
	return float64(100+bonusPct) / 100 * float64(min(max(durability, 0), 100)) / 100
}

// VillageBuilding is a working building of a village. It takes no workers of the city (P-076).
type VillageBuilding struct {
	ID         string
	Level      int
	Durability int
}
