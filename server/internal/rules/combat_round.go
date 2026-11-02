package rules

import (
	"errors"
	"math"
)

// Combat model of ML-M07 (GAME_RULES R-CMB-11..R-CMB-16). Pure functions, no
// RNG: every sampled value the sources leave UNKNOWN is replaced by the
// deterministic engine behaviour of R-CMB-4 (floor kills, carried wounds).
// Nothing here is wired into Resolve; callers opt in by building a CombatSetup
// with values read from a pack.

// Documented limits (COMBAT_HEROES_SOCIAL CS-04, RULES_FROM_TABS §2).
const (
	DefaultMaxRounds       = 20
	DefaultDefenseCap      = 50.0
	DefaultScrollDefCap    = 75.0
	DefaultMaxHPReduction  = 75.0
	DefaultMaxAttReduction = 90.0
)

// CombatGroup is one unit group; slice order is the left-to-right order.
type CombatGroup struct {
	ID            string
	Owner         string
	Race          string
	Class         string
	Count         int64
	Attack        float64
	Defense       float64 // percent, before bonuses and clamp
	HP            float64
	Mercenary     bool
	Reinforcement bool // reinforcement slot: no fortification bonus
	wounds        float64
}

// CombatParams is pack-supplied data. Zero numeric fields fall back to the documented defaults.
type CombatParams struct {
	MaxRounds             int
	DefenseCap            float64
	ScrollDefenseCap      float64
	MaxHPReductionPct     float64
	MaxAttackReductionPct float64
	Pursuit               map[string]string             // pursuer class -> victim class
	TerrainAttackPct      map[string]map[string]float64 // terrain -> class -> percent
	HomeLand              map[string][]string           // terrain -> races
	HomeLandDefense       float64
}

// CombatSide is one army side.
type CombatSide struct {
	Groups             []CombatGroup
	TowerAttack        float64
	AttackReductionPct float64
	HPReductionPct     float64
	RetreatPct         float64 // 0 = never retreats
	ScrollCap          bool    // scroll raises the defence cap
}

// CombatSetup is the full input of one battle.
type CombatSetup struct {
	Terrain          string
	Attacker         CombatSide
	Defender         CombatSide
	FortKills        int64   // units the defender's fortification kills
	FortDefenseBonus float64 // added to garrison (non-reinforcement) defence
	Params           CombatParams
}

// CombatOutcome is the result of RunCombat.
type CombatOutcome struct {
	Winner       string // "attacker" or "defender"
	Reason       string // fortification, attacker_wiped, defender_wiped, attacker_retreat, defender_retreat, both_retreat, timeout, undefended
	Rounds       int
	FortKilled   []int64 // per attacker group
	Attacker     []CombatGroup
	Defender     []CombatGroup
	AttackerLost int64
	DefenderLost int64
}

func (p CombatParams) norm() CombatParams {
	d := func(v *float64, def float64) {
		if *v == 0 {
			*v = def
		}
	}
	if p.MaxRounds == 0 {
		p.MaxRounds = DefaultMaxRounds
	}
	d(&p.DefenseCap, DefaultDefenseCap)
	d(&p.ScrollDefenseCap, DefaultScrollDefCap)
	d(&p.MaxHPReductionPct, DefaultMaxHPReduction)
	d(&p.MaxAttackReductionPct, DefaultMaxAttReduction)
	return p
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func sumCount(g []CombatGroup) (n int64) {
	for _, x := range g {
		n += x.Count
	}
	return
}

// FortificationKills distributes kills over non-mercenary groups in proportion
// to group size, regardless of strength or level. Fractional shares are
// floored (rounding is UNKNOWN in the source; floor matches R-CMB-4).
func FortificationKills(groups []CombatGroup, kills int64) []int64 {
	out := make([]int64, len(groups))
	var elig int64
	for _, g := range groups {
		if !g.Mercenary {
			elig += g.Count
		}
	}
	if elig == 0 || kills <= 0 {
		return out
	}
	k := min(kills, elig)
	for i, g := range groups {
		if !g.Mercenary {
			out[i] = min(g.Count, int64(math.Floor(float64(k)*float64(g.Count)/float64(elig))))
		}
	}
	return out
}

func (s *CombatSetup) effDefense(g CombatGroup, defender bool, sd CombatSide) float64 {
	p := s.Params
	d := g.Defense
	if defender && !g.Reinforcement {
		d += s.FortDefenseBonus
	}
	for _, r := range p.HomeLand[s.Terrain] {
		if r == g.Race {
			d += p.HomeLandDefense
			break
		}
	}
	cp := p.DefenseCap
	if sd.ScrollCap {
		cp = p.ScrollDefenseCap
	}
	return clamp(d, 0, cp)
}

// roundDamage returns post-defence damage per target group of `to` caused by `from`.
func (s *CombatSetup) roundDamage(from, to CombatSide, toIsDef bool) []float64 {
	p := s.Params
	red := 1 - clamp(from.AttackReductionPct, 0, p.MaxAttackReductionPct)/100
	att := func(g CombatGroup) float64 {
		return float64(g.Count) * g.Attack * (1 + clamp(p.TerrainAttackPct[s.Terrain][g.Class], -100, 1e9)/100)
	}
	total := from.TowerAttack
	for _, g := range from.Groups {
		total += att(g)
	}
	N := float64(sumCount(to.Groups))
	raw := make([]float64, len(to.Groups))
	if N == 0 {
		return raw
	}
	for i, t := range to.Groups {
		raw[i] = total * red * float64(t.Count) / N
	}
	for _, pg := range from.Groups {
		v, ok := p.Pursuit[pg.Class]
		if !ok {
			continue
		}
		var nv float64
		for _, t := range to.Groups {
			if t.Class == v {
				nv += float64(t.Count)
			}
		}
		if nv == 0 {
			continue
		}
		for i, t := range to.Groups {
			if t.Class == v {
				raw[i] += att(pg) * red * float64(t.Count) / nv
			}
		}
	}
	for i, t := range to.Groups {
		raw[i] *= 1 - s.effDefense(t, toIsDef, to)/100
	}
	return raw
}

// strikeGroups applies damage with carried wounds and returns the excess of destroyed groups.
func strikeGroups(gs []CombatGroup, dmg []float64, hpRed float64) (excess float64) {
	for i := range gs {
		g := &gs[i]
		if g.Count == 0 || dmg[i] <= 0 {
			continue
		}
		hp := math.Max(1, g.HP*(1-hpRed/100))
		pool := float64(g.Count)*hp - g.wounds
		if dmg[i] >= pool {
			excess += dmg[i] - pool
			g.Count, g.wounds = 0, 0
			continue
		}
		k := math.Floor((dmg[i] + g.wounds) / hp)
		g.Count -= int64(k)
		g.wounds = dmg[i] + g.wounds - k*hp
	}
	return
}

// spreadDamage = strikeGroups + residual damage redistributed over the remaining
// groups in proportion to their counts until nothing is left (R-CMB-13).
func spreadDamage(gs []CombatGroup, dmg []float64, hpRed float64) {
	ex := strikeGroups(gs, dmg, hpRed)
	for pass := 0; ex > 1e-9 && pass <= len(gs); pass++ {
		N := float64(sumCount(gs))
		if N == 0 {
			return
		}
		d := make([]float64, len(gs))
		for i, g := range gs {
			d[i] = ex * float64(g.Count) / N
		}
		ex = strikeGroups(gs, d, hpRed)
	}
}

func reached(s CombatSide, start, now int64) bool {
	if now == 0 {
		return true
	}
	return s.RetreatPct > 0 && float64(start-now)*100 >= s.RetreatPct*float64(start)
}

// RunCombat runs fortification phase, then up to MaxRounds rounds. It does not modify the input slices.
func RunCombat(in CombatSetup) (CombatOutcome, error) {
	s := in
	s.Params = in.Params.norm()
	s.Attacker.Groups = append([]CombatGroup(nil), in.Attacker.Groups...)
	s.Defender.Groups = append([]CombatGroup(nil), in.Defender.Groups...)
	if s.Params.MaxRounds < 1 {
		return CombatOutcome{}, errors.New("combat: MaxRounds must be positive")
	}
	startA, startD := sumCount(s.Attacker.Groups), sumCount(s.Defender.Groups)
	out := CombatOutcome{}
	finish := func(w, r string) (CombatOutcome, error) {
		out.Winner, out.Reason = w, r
		out.Attacker, out.Defender = s.Attacker.Groups, s.Defender.Groups
		out.AttackerLost, out.DefenderLost = startA-sumCount(s.Attacker.Groups), startD-sumCount(s.Defender.Groups)
		return out, nil
	}
	if startD == 0 {
		return finish("attacker", "undefended")
	}
	out.FortKilled = FortificationKills(s.Attacker.Groups, s.FortKills)
	for i, k := range out.FortKilled {
		s.Attacker.Groups[i].Count -= k
	}
	if sumCount(s.Attacker.Groups) == 0 {
		return finish("defender", "fortification")
	}
	// The retreat limit counts units present after the fortification round (UNKNOWN in source).
	baseA := sumCount(s.Attacker.Groups)
	for r := 1; r <= s.Params.MaxRounds; r++ {
		out.Rounds = r
		dmgToD := s.roundDamage(s.Attacker, s.Defender, true)
		dmgToA := s.roundDamage(s.Defender, s.Attacker, false)
		spreadDamage(s.Defender.Groups, dmgToD, s.Defender.HPReductionPct)
		spreadDamage(s.Attacker.Groups, dmgToA, s.Attacker.HPReductionPct)
		a, d := reached(s.Attacker, baseA, sumCount(s.Attacker.Groups)), reached(s.Defender, startD, sumCount(s.Defender.Groups))
		switch {
		case a && d:
			return finish("defender", "both_retreat")
		case d:
			if sumCount(s.Defender.Groups) == 0 {
				return finish("attacker", "defender_wiped")
			}
			return finish("attacker", "defender_retreat")
		case a:
			if sumCount(s.Attacker.Groups) == 0 {
				return finish("defender", "attacker_wiped")
			}
			return finish("defender", "attacker_retreat")
		}
	}
	return finish("defender", "timeout")
}
