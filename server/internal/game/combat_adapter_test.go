package game

import (
	"reflect"
	"testing"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

func testCombatRules() *pack.CombatRules {
	return &pack.CombatRules{MaxRounds: 20, DefenseCap: 50, ScrollDefenseCap: 75, MaxHPReductionPct: 75, MaxAttackReductionPct: 90}
}

func stack(group int, id, class string, n int64, atk, def, hp float64) rules.Stack {
	return rules.Stack{UnitID: id, Class: class, Count: n, Attack: atk, Defense: def, HP: hp, Group: group, Score: 1}
}

func army0() map[int]combatArmy { return map[int]combatArmy{0: {Owner: "1"}} }

// CS-T03: fortification kills are proportional to group size; fractions are floored.
func TestAdapterFortificationKills(t *testing.T) {
	cr := testCombatRules()
	cr.MaxRounds = 1
	in := combatInput{
		Attacker: []rules.Stack{stack(0, "a", "infantry", 30, 0, 0, 10), stack(0, "b", "infantry", 10, 0, 0, 10)},
		Defender: []rules.Stack{stack(0, "d", "infantry", 5, 0, 0, 10)}, AttArmies: army0(), DefArmies: army0(), FortKills: 20,
	}
	res, err := runCombatModel(cr, in)
	if err != nil {
		t.Fatal(err)
	}
	if res.AttackerLosses["a"] != 15 || res.AttackerLosses["b"] != 5 {
		t.Fatalf("20 kills over 30:10: %v", res.AttackerLosses)
	}
	in.FortKills = 7 // 5.25 and 1.75 floored
	res, _ = runCombatModel(cr, in)
	if res.AttackerLosses["a"] != 5 || res.AttackerLosses["b"] != 1 {
		t.Fatalf("7 kills: %v", res.AttackerLosses)
	}
	in.FortKills = 1000 // wipes the attacker before round one
	res, _ = runCombatModel(cr, in)
	if res.AttackerWon || len(res.Rounds) != 0 || res.AttackerLeft["a"] != 0 {
		t.Fatalf("fortification wipe: %+v", res)
	}
}

// CS-T04: the pursuer hits its victim class a second time.
func TestAdapterPursuitRound(t *testing.T) {
	cr := testCombatRules()
	cr.MaxRounds = 1
	in := combatInput{
		Attacker:  []rules.Stack{stack(0, "p", "cavalry", 10, 10, 0, 100)},
		Defender:  []rules.Stack{stack(0, "v", "infantry", 30, 0, 0, 100), stack(0, "o", "ranged", 10, 0, 0, 100)},
		AttArmies: army0(), DefArmies: army0(),
	}
	res, _ := runCombatModel(cr, in)
	if len(res.DefenderLosses) != 0 { // 75 and 25 damage, no kill
		t.Fatalf("without pursuit: %v", res.DefenderLosses)
	}
	cr.Pursuit = map[string]string{"cavalry": "infantry"}
	res, _ = runCombatModel(cr, in)
	if res.DefenderLosses["v"] != 1 || res.DefenderLosses["o"] != 0 { // 75 + 100 pursuit = 175 on the victim only
		t.Fatalf("with pursuit: %v", res.DefenderLosses)
	}
}

// CS-T05: retreat thresholds, simultaneous retreat and the round limit.
func TestAdapterEndAndRetreat(t *testing.T) {
	cr := testCombatRules()
	mk := func(attN, defN int64, attAtk float64) combatInput {
		return combatInput{
			Attacker:  []rules.Stack{stack(0, "a", "infantry", attN, attAtk, 0, 10)},
			Defender:  []rules.Stack{stack(0, "d", "infantry", defN, 10, 0, 10)},
			AttArmies: army0(), DefArmies: army0(), AttRetreatPct: 100, DefRetreatPct: 100,
		}
	}
	in := mk(100, 60, 5)
	in.AttRetreatPct = 30
	res, _ := runCombatModel(cr, in)
	if res.AttackerWon || !res.AttackerRetreated || len(res.Rounds) != 1 {
		t.Fatalf("attacker retreat: won=%v retreated=%v rounds=%d", res.AttackerWon, res.AttackerRetreated, len(res.Rounds))
	}
	in = mk(100, 100, 10)
	in.AttRetreatPct, in.DefRetreatPct = 10, 10
	res, _ = runCombatModel(cr, in)
	if res.AttackerWon || len(res.Rounds) != 1 { // equal time: the defender holds
		t.Fatalf("both retreat: won=%v rounds=%d", res.AttackerWon, len(res.Rounds))
	}
	in = mk(100, 100, 4)
	in.Defender[0].Attack = 1
	in.DefRetreatPct = 10
	res, _ = runCombatModel(cr, in)
	if !res.AttackerWon || !res.DefenderRetreated || res.DefenderLeft["d"] == 0 {
		t.Fatalf("defender retreat: %+v", res)
	}
	in = mk(1000, 1000, 0)
	in.Defender[0].Attack = 0
	res, _ = runCombatModel(cr, in)
	if res.AttackerWon || len(res.Rounds) != 20 {
		t.Fatalf("round limit: won=%v rounds=%d", res.AttackerWon, len(res.Rounds))
	}
}

// Reinforcements get no fortification bonus; the garrison does.
func TestAdapterReinforcementGetsNoFortBonus(t *testing.T) {
	cr := testCombatRules()
	cr.MaxRounds = 1
	in := combatInput{
		Attacker:  []rules.Stack{stack(0, "a", "infantry", 10, 20, 0, 1000)},
		Defender:  []rules.Stack{stack(0, "garrison", "infantry", 10, 0, 0, 10), stack(1, "helper", "infantry", 10, 0, 0, 10)},
		AttArmies: army0(),
		DefArmies: map[int]combatArmy{0: {Owner: "2"}, 1: {Order: 7, Owner: "3", Reinforcement: true}},
		FortBonus: 40,
	}
	res, _ := runCombatModel(cr, in)
	// 200 damage split 100:100; garrison keeps 60 after 40 % defence (6 kills), the helper takes all 100 (10 kills).
	if res.DefenderLosses["garrison"] != 6 || res.DefenderLosses["helper"] != 10 {
		t.Fatalf("fort bonus only for the garrison: %v", res.DefenderLosses)
	}
}

func TestAdapterDeterministicAndOrderIndependent(t *testing.T) {
	cr := testCombatRules()
	cr.Pursuit = map[string]string{"cavalry": "infantry"}
	armies := map[int]combatArmy{0: {Owner: "2"}, 1: {Order: 9, Owner: "3", Reinforcement: true}, 2: {Order: 5, Owner: "4", Reinforcement: true}}
	def := []rules.Stack{
		stack(0, "g1", "infantry", 40, 6, 5, 30), stack(0, "g2", "ranged", 20, 9, 0, 20),
		stack(1, "h1", "infantry", 30, 5, 10, 25), stack(2, "h2", "cavalry", 15, 12, 0, 40),
	}
	in := combatInput{
		Attacker: []rules.Stack{stack(0, "a1", "cavalry", 50, 11, 0, 35), stack(0, "a2", "infantry", 60, 7, 8, 30)},
		Defender: def, AttArmies: army0(), DefArmies: armies, AttRetreatPct: 60, DefRetreatPct: 100, FortKills: 12, FortBonus: 5,
	}
	a, _ := runCombatModel(cr, in)
	b, _ := runCombatModel(cr, in)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("repeat run differs")
	}
	rev := in
	rev.Defender = []rules.Stack{def[3], def[2], def[1], def[0]}
	c, _ := runCombatModel(cr, rev)
	if !reflect.DeepEqual(a.DefenderLosses, c.DefenderLosses) || !reflect.DeepEqual(a.AttackerLosses, c.AttackerLosses) || a.AttackerWon != c.AttackerWon {
		t.Fatalf("input order changed the result: %v vs %v", a.DefenderLosses, c.DefenderLosses)
	}
	g, _ := toGroups(def, armies)
	if got := []string{g[0].ID, g[1].ID, g[2].ID, g[3].ID}; !reflect.DeepEqual(got, []string{"0/g1", "0/g2", "2/h2", "1/h1"}) {
		t.Fatalf("groups must follow mission order: %v", got)
	}
}

func TestFortRow(t *testing.T) {
	cr := &pack.CombatRules{FortKills: []int64{30, 60}, FortDefenseBonus: []float64{2, 3}}
	for _, tc := range []struct {
		level int
		kills int64
		bonus float64
	}{{0, 0, 0}, {1, 30, 2}, {2, 60, 3}, {5, 60, 3}} {
		if k, b := fortRow(cr, tc.level); k != tc.kills || b != tc.bonus {
			t.Fatalf("level %d: %d %v", tc.level, k, b)
		}
	}
	if k, b := fortRow(&pack.CombatRules{}, 3); k != 0 || b != 0 {
		t.Fatal("empty table must give no fortification")
	}
}
