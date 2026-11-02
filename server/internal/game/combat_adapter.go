package game

import (
	"sort"
	"strconv"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// CombatEngineID names the combat model in battle reports (ML-M07).
const (
	combatEngineLegacy = "resolve"
	combatEngineModel  = "combat_v1"
)

// combatArmy describes one owner group of a side. Order sorts groups:
// the garrison first, then reinforcements by mission id.
type combatArmy struct {
	Order         int64
	Owner         string
	Race          string
	Reinforcement bool
}

// combatInput is the pure input of one battle for the ML-M07 model.
type combatInput struct {
	Terrain       string
	Attacker      []rules.Stack
	Defender      []rules.Stack
	AttArmies     map[int]combatArmy // by Stack.Group
	DefArmies     map[int]combatArmy
	AttRetreatPct int // legacy semantics: 100 = never retreats
	DefRetreatPct int
	FortKills     int64
	FortBonus     float64
}

// fortRow returns the fortification kills and defence bonus for a building level.
// Levels above the table use its last row; level 0 or an empty table gives none.
func fortRow(cr *pack.CombatRules, level int) (int64, float64) {
	n := min(len(cr.FortKills), len(cr.FortDefenseBonus))
	if level <= 0 || n == 0 {
		return 0, 0
	}
	i := min(level, n) - 1
	return cr.FortKills[i], cr.FortDefenseBonus[i]
}

// toGroups maps stacks to combat groups ordered by (army order, unit id).
// idx[i] is the index in stacks of group i.
func toGroups(stacks []rules.Stack, armies map[int]combatArmy) (groups []rules.CombatGroup, idx []int) {
	idx = make([]int, len(stacks))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		sa, sb := stacks[idx[a]], stacks[idx[b]]
		if oa, ob := armies[sa.Group].Order, armies[sb.Group].Order; oa != ob {
			return oa < ob
		}
		if sa.Group != sb.Group {
			return sa.Group < sb.Group
		}
		return sa.UnitID < sb.UnitID
	})
	for _, i := range idx {
		s, a := stacks[i], armies[stacks[i].Group]
		groups = append(groups, rules.CombatGroup{
			ID: strconv.Itoa(s.Group) + "/" + s.UnitID, Owner: a.Owner, Race: a.Race, Class: s.Class,
			Count: s.Count, Attack: s.Attack, Defense: s.Defense, HP: s.HP, Reinforcement: a.Reinforcement,
		})
	}
	return groups, idx
}

// fromGroups returns the stacks with the surviving counts from groups.
func fromGroups(stacks []rules.Stack, idx []int, groups []rules.CombatGroup) []rules.Stack {
	out := make([]rules.Stack, 0, len(stacks))
	for g, i := range idx {
		s := stacks[i]
		s.Count = groups[g].Count
		out = append(out, s)
	}
	return out
}

func pid(id int64) string { return strconv.FormatInt(id, 10) }

func retreatPct(legacy int) float64 {
	if legacy <= 0 || legacy >= 100 {
		return 0
	}
	return float64(legacy)
}

func unitCounts(st []rules.Stack) map[string]int64 {
	m := map[string]int64{}
	for _, s := range st {
		m[s.UnitID] += s.Count
	}
	return m
}

// runCombatModel resolves a battle with rules.RunCombat and returns the result
// in the shape of rules.BattleResult, so the mission code stays unchanged.
// It reads no database rows and is deterministic for equal input.
func runCombatModel(cr *pack.CombatRules, in combatInput) (rules.BattleResult, error) {
	ag, ai := toGroups(in.Attacker, in.AttArmies)
	dg, di := toGroups(in.Defender, in.DefArmies)
	out, err := rules.RunCombat(rules.CombatSetup{
		Terrain:   in.Terrain,
		Attacker:  rules.CombatSide{Groups: ag, RetreatPct: retreatPct(in.AttRetreatPct)},
		Defender:  rules.CombatSide{Groups: dg, RetreatPct: retreatPct(in.DefRetreatPct)},
		FortKills: in.FortKills, FortDefenseBonus: in.FortBonus,
		Params: rules.CombatParams{
			MaxRounds: cr.MaxRounds, DefenseCap: cr.DefenseCap, ScrollDefenseCap: cr.ScrollDefenseCap,
			MaxHPReductionPct: cr.MaxHPReductionPct, MaxAttackReductionPct: cr.MaxAttackReductionPct,
			Pursuit: cr.Pursuit, TerrainAttackPct: cr.TerrainAttackPct, HomeLand: cr.HomeLand, HomeLandDefense: cr.HomeLandDefense,
		},
	})
	if err != nil {
		return rules.BattleResult{}, err
	}
	res := rules.BattleResult{
		AttackerStart: unitCounts(in.Attacker), DefenderStart: unitCounts(in.Defender),
		AttackerFinal: fromGroups(in.Attacker, ai, out.Attacker), DefenderFinal: fromGroups(in.Defender, di, out.Defender),
		AttackerLosses: map[string]int64{}, DefenderLosses: map[string]int64{},
		AttackerWon:       out.Winner == "attacker",
		AttackerRetreated: out.Reason == "attacker_retreat" || out.Reason == "both_retreat",
		DefenderRetreated: out.Reason == "defender_retreat",
	}
	for r := 1; r <= out.Rounds; r++ { // per-round damage is not produced by the model
		res.Rounds = append(res.Rounds, rules.RoundLog{Round: r, AttackerLost: map[string]int64{}, DefenderLost: map[string]int64{}})
	}
	res.AttackerLeft, res.DefenderLeft = unitCounts(res.AttackerFinal), unitCounts(res.DefenderFinal)
	score := map[string]int{}
	for _, s := range append(append([]rules.Stack(nil), in.Attacker...), in.Defender...) {
		score[s.UnitID] = s.Score
	}
	for u, n := range res.AttackerStart {
		if l := n - res.AttackerLeft[u]; l > 0 {
			res.AttackerLosses[u] = l
			res.AttackerScoreLost += l * int64(score[u])
		}
	}
	for u, n := range res.DefenderStart {
		if l := n - res.DefenderLeft[u]; l > 0 {
			res.DefenderLosses[u] = l
			res.DefenderScoreLost += l * int64(score[u])
		}
	}
	return res, nil
}

// resolveBattle uses the combat model when the pack has params.combat and
// rules.Resolve otherwise. It returns the engine id for the battle report.
func (c *pctx) resolveBattle(m *Mission, in combatInput) (rules.BattleResult, string, error) {
	cr := c.p.Params.Combat
	if cr == nil {
		return rules.Resolve(in.Attacker, in.Defender, c.battleOpts(m)), combatEngineLegacy, nil
	}
	in.AttRetreatPct = c.battleOpts(m).AttRetreatPct
	in.DefRetreatPct = c.p.Params.DefenderRetreatPct
	res, err := runCombatModel(cr, in)
	return res, combatEngineModel, err
}
