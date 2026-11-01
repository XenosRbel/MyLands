package rules

import (
	"hash/fnv"

	"realmforge/server/internal/pack"
)

// Outer estate site generation (ML-M02, PROPOSED P-041). A separate hash per tile and draw keeps
// GenerateMap unchanged: a new draw in its single stream would shift every later tile.

// EstateSite is a generated estate site.
type EstateSite struct {
	DefID           string
	Level           int
	Resource        string // the resource of a random-resource estate, otherwise the fixed one
	LifetimeSeconds int64
}

func estateHash(seed int64, x, y int, salt string) uint64 {
	h := fnv.New64a()
	for _, v := range []int64{seed, int64(x), int64(y)} {
		for i := 0; i < 8; i++ {
			h.Write([]byte{byte(v >> (8 * i))})
		}
	}
	h.Write([]byte(salt))
	return h.Sum64()
}

func pickWeighted(roll uint64, weights []int) int {
	total := 0
	for _, w := range weights {
		total += max(w, 0)
	}
	if total <= 0 {
		return -1
	}
	r := int(roll % uint64(total))
	for i, w := range weights {
		if w = max(w, 0); r < w {
			return i
		}
		r -= w
	}
	return -1
}

// EstateSiteAt decides whether the tile (x, y) holds an estate site and what kind.
// The caller must pass only free tiles: no city, no neutral site, passable terrain.
func EstateSiteAt(par *pack.EstateParams, defs []pack.EstateDef, seed int64, x, y int) (EstateSite, bool) {
	if par == nil || par.SiteChancePermille <= 0 || estateHash(seed, x, y, "estate")%1000 >= uint64(par.SiteChancePermille) {
		return EstateSite{}, false
	}
	weights := make([]int, len(defs))
	for i, d := range defs {
		weights[i] = d.SiteWeight
	}
	i := pickWeighted(estateHash(seed, x, y, "type"), weights)
	if i < 0 {
		return EstateSite{}, false
	}
	d := defs[i]
	s := EstateSite{DefID: d.ID, Level: 1, Resource: d.Resource}
	if len(d.LevelWeights) > 0 {
		if lvl := pickWeighted(estateHash(seed, x, y, "level"), d.LevelWeights); lvl >= 0 {
			s.Level = lvl + 1
		}
	}
	if s.Resource == "" && len(d.ResourcePool) > 0 {
		s.Resource = d.ResourcePool[estateHash(seed, x, y, "resource")%uint64(len(d.ResourcePool))]
	}
	lo, hi := int64(d.LifetimeDays[0])*86400, int64(d.LifetimeDays[1])*86400
	s.LifetimeSeconds = lo + int64(estateHash(seed, x, y, "life")%uint64(hi-lo+1))
	return s, true
}
