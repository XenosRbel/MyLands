package rules

import (
	"reflect"
	"testing"
)

func cg(id, class string, n int64, a, d, hp float64) CombatGroup {
	return CombatGroup{ID: id, Owner: "x", Class: class, Count: n, Attack: a, Defense: d, HP: hp}
}

var testPursuit = map[string]string{"c1": "c2", "c2": "c3", "c3": "c4", "c4": "c1"}

// CS-T03: kills are proportional to group size, not strength; mercenaries excluded; floor on fractions.
func TestFortificationKills(t *testing.T) {
	g := []CombatGroup{cg("a", "w", 30, 99, 0, 99), cg("b", "w", 10, 1, 0, 1), cg("m", "w", 500, 1, 0, 1), cg("c", "w", 60, 5, 0, 5)}
	g[2].Mercenary = true
	got := FortificationKills(g, 50)
	if want := []int64{15, 5, 0, 30}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := FortificationKills(g, 7); !reflect.DeepEqual(got, []int64{2, 0, 0, 4}) { // 2.1, 0.7, 4.2 floored
		t.Fatalf("fractional: %v", got)
	}
	if got := FortificationKills(g, 100000); !reflect.DeepEqual(got, []int64{30, 10, 0, 60}) {
		t.Fatalf("cap: %v", got)
	}
}

func TestFortificationBonusGarrisonOnly(t *testing.T) {
	s := &CombatSetup{FortDefenseBonus: 10, Params: CombatParams{}.norm()}
	if d := s.effDefense(cg("g", "w", 1, 1, 5, 1), true, CombatSide{}); d != 15 {
		t.Fatalf("garrison %v", d)
	}
	r := cg("r", "w", 1, 1, 5, 1)
	r.Reinforcement = true
	if d := s.effDefense(r, true, CombatSide{}); d != 5 {
		t.Fatalf("reinforcement %v", d)
	}
}

func TestDefenseClampAndHomeLand(t *testing.T) {
	s := &CombatSetup{Terrain: "t", Params: CombatParams{HomeLand: map[string][]string{"t": {"elf"}}, HomeLandDefense: 25}.norm()}
	g := cg("g", "w", 1, 1, 40, 1)
	g.Race = "elf"
	if d := s.effDefense(g, false, CombatSide{}); d != 50 {
		t.Fatalf("cap 50, got %v", d)
	}
	if d := s.effDefense(g, false, CombatSide{ScrollCap: true}); d != 65 {
		t.Fatalf("scroll got %v", d)
	}
	g.Defense = 90
	if d := s.effDefense(g, false, CombatSide{ScrollCap: true}); d != 75 {
		t.Fatalf("scroll cap 75, got %v", d)
	}
	if d := s.effDefense(cg("n", "w", 1, 1, -5, 1), false, CombatSide{}); d != 0 {
		t.Fatalf("floor 0, got %v", d)
	}
}

// CS-T04: distribution by counts, pursuit extra attack, residual damage, reduction caps.
func TestRoundDistributionAndPursuit(t *testing.T) {
	s := &CombatSetup{Params: CombatParams{Pursuit: testPursuit}.norm()}
	att := CombatSide{Groups: []CombatGroup{cg("p", "c1", 10, 10, 0, 100)}, TowerAttack: 100}
	def := CombatSide{Groups: []CombatGroup{cg("v", "c2", 30, 1, 0, 100), cg("o", "c3", 10, 1, 0, 100)}}
	got := s.roundDamage(att, def, true)
	// total 200 split 30:10 = 150/50; pursuit extra 100 only on c2 victim.
	if got[0] != 250 || got[1] != 50 {
		t.Fatalf("got %v", got)
	}
}

func TestRoundDefenseAndAttackReductionCap(t *testing.T) {
	s := &CombatSetup{Params: CombatParams{Pursuit: testPursuit}.norm()}
	att := CombatSide{Groups: []CombatGroup{cg("p", "c1", 10, 10, 0, 1)}, AttackReductionPct: 200}
	def := CombatSide{Groups: []CombatGroup{cg("v", "c2", 10, 1, 20, 1)}}
	got := s.roundDamage(att, def, false)
	// (100 + 100 pursuit) * 0.1 * 0.8
	if d := got[0] - 16; d > 1e-9 || d < -1e-9 {
		t.Fatalf("got %v", got)
	}
}

func TestResidualDamageRedistributed(t *testing.T) {
	gs := []CombatGroup{cg("a", "w", 2, 0, 0, 10), cg("b", "w", 10, 0, 0, 10), cg("c", "w", 10, 0, 0, 10)}
	spreadDamage(gs, []float64{50, 0, 0}, 0) // a absorbs 20, 30 left over, split 10:10 -> 15 each -> 1 kill each, 5 wound
	if gs[0].Count != 0 || gs[1].Count != 9 || gs[2].Count != 9 || gs[1].wounds != 5 {
		t.Fatalf("%+v", gs)
	}
	// HP reduction is capped by the caller via params; applyHits uses the value as given.
	one := []CombatGroup{cg("a", "w", 10, 0, 0, 100)}
	spreadDamage(one, []float64{250}, 50) // hp 50 -> 5 kills
	if one[0].Count != 5 {
		t.Fatalf("%+v", one)
	}
}

func TestTerrainAttack(t *testing.T) {
	s := &CombatSetup{Terrain: "hill", Params: CombatParams{TerrainAttackPct: map[string]map[string]float64{"hill": {"w": -50}}}.norm()}
	got := s.roundDamage(CombatSide{Groups: []CombatGroup{cg("a", "w", 10, 10, 0, 1)}}, CombatSide{Groups: []CombatGroup{cg("d", "w", 1, 1, 0, 1)}}, true)
	if got[0] != 50 {
		t.Fatalf("got %v", got)
	}
}

func setup(attN, defN int64, aRet, dRet float64) CombatSetup {
	return CombatSetup{
		Attacker: CombatSide{Groups: []CombatGroup{cg("a", "w", attN, 10, 0, 10)}, RetreatPct: aRet},
		Defender: CombatSide{Groups: []CombatGroup{cg("d", "w", defN, 10, 0, 10)}, RetreatPct: dRet},
	}
}

// CS-T05
func TestEndAndRetreat(t *testing.T) {
	// attacker retreats at 30% (round 1: defender kills 60 of 100 attackers... use small defender)
	o, _ := RunCombat(setup(100, 40, 30, 0)) // both reach their limit in round 1 (defender wiped): defender wins
	if o.Winner != "defender" || o.Reason != "both_retreat" {
		t.Fatalf("%+v", o)
	}
	s0 := setup(100, 60, 30, 0)
	s0.Attacker.Groups[0].Attack = 5 // dmg to A 600/10 = 60 kills; to D 500/10 = 50 of 60
	o, _ = RunCombat(s0)
	if o.Winner != "defender" || o.Reason != "attacker_retreat" || o.Rounds != 1 {
		t.Fatalf("%+v", o)
	}
	o, _ = RunCombat(setup(100, 40, 0, 30)) // attacker wipes the defender
	if o.Winner != "attacker" || o.Reason != "defender_wiped" {
		t.Fatalf("%+v", o)
	}
	// equal time: both reach limit in one round -> defender wins
	o, _ = RunCombat(setup(100, 100, 10, 10))
	if o.Winner != "defender" || o.Reason != "both_retreat" || o.Rounds != 1 {
		t.Fatalf("%+v", o)
	}
	// one-sided defender retreat with survivors
	s := setup(100, 100, 0, 10)
	s.Attacker.Groups[0].Attack = 4
	s.Defender.Groups[0].Attack = 1
	o, _ = RunCombat(s)
	if o.Winner != "attacker" || o.Reason != "defender_retreat" || o.Defender[0].Count == 0 {
		t.Fatalf("%+v", o)
	}
}

func TestTimeoutAndMaxRounds(t *testing.T) {
	s := setup(1000, 1000, 0, 0)
	s.Attacker.Groups[0].Attack, s.Defender.Groups[0].Attack = 0, 0
	o, _ := RunCombat(s)
	if o.Winner != "defender" || o.Reason != "timeout" || o.Rounds != 20 {
		t.Fatalf("%+v", o)
	}
	s.Params.MaxRounds = 3
	o, _ = RunCombat(s)
	if o.Rounds != 3 {
		t.Fatalf("%+v", o)
	}
}

func TestFortificationPhaseInBattle(t *testing.T) {
	s := setup(10, 5, 0, 0)
	s.FortKills = 10
	o, _ := RunCombat(s)
	if o.Winner != "defender" || o.Reason != "fortification" || o.Rounds != 0 || o.FortKilled[0] != 10 {
		t.Fatalf("%+v", o)
	}
	o, _ = RunCombat(setup(10, 0, 0, 0))
	if o.Winner != "attacker" || o.Reason != "undefended" {
		t.Fatalf("%+v", o)
	}
}

func TestCombatDeterministic(t *testing.T) {
	s := setup(100, 90, 50, 50)
	s.Params.Pursuit = testPursuit
	a, _ := RunCombat(s)
	b, _ := RunCombat(s)
	if !reflect.DeepEqual(a, b) || s.Attacker.Groups[0].Count != 100 {
		t.Fatal("not deterministic or input mutated")
	}
}

// Source example: 10 warriors and 100 carriers dead, quota 20 -> 10 + 10.
func TestResurrect(t *testing.T) {
	fallen := []Fallen{{"me", 10}, {"me", 100}}
	if got := Resurrect([]Healer{{"me", 10, 2}}, fallen); !reflect.DeepEqual(got, []int64{10, 10}) {
		t.Fatalf("%v", got)
	}
	// own first, then ally; quota 5 with 2 own dead leaves 3 for the ally.
	got := Resurrect([]Healer{{"me", 5, 1}}, []Fallen{{"ally", 9}, {"me", 2}})
	if !reflect.DeepEqual(got, []int64{3, 2}) {
		t.Fatalf("%v", got)
	}
	if got := Resurrect(nil, fallen); got[0] != 0 || got[1] != 0 {
		t.Fatalf("%v", got)
	}
}
