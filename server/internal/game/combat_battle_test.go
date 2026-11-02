package game_test

import (
	"reflect"
	"testing"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
)

func combatPackParams(p *pack.Params) {
	p.Combat = &pack.CombatRules{
		MaxRounds: 20, DefenseCap: 50, ScrollDefenseCap: 75, MaxHPReductionPct: 75, MaxAttackReductionPct: 90,
		Pursuit:      map[string]string{"cavalry": "infantry"},
		FortBuilding: "barracks", FortKills: []int64{20, 40}, FortDefenseBonus: []float64{2, 3},
	}
}

// battleReport runs an attack of n riders on a defender with spears and returns the defender's report data.
func battleReport(t *testing.T, mut func(*pack.Params), riders, spears int64, fortLevel int) map[string]any {
	t.Helper()
	e := newParamsEnv(t, mut)
	a, d := e.player("att"), e.player("def")
	e.setUnits(a, map[string]int64{"rider": riders})
	e.setUnits(d, map[string]int64{"spear": spears})
	if fortLevel > 0 {
		e.setBuildings(d, map[string]int{"barracks": fortLevel})
	}
	dx, dy := e.location(d)
	m := e.sendAttack(a, dx, dy, riders)
	e.clk.Set(m.ArriveAt)
	e.processAll()
	reps, err := e.pl(d, func(c game.PCtx) (any, error) { return c.Reports(0, 10) })
	if err != nil {
		t.Fatal(err)
	}
	rows := reps.([]game.ReportRow)
	if len(rows) != 1 {
		t.Fatalf("want one battle report, got %d", len(rows))
	}
	return rows[0].Data
}

func lossesOf(t *testing.T, data map[string]any, key string) map[string]any {
	t.Helper()
	b, ok := data["battle"].(map[string]any)
	if !ok {
		t.Fatalf("battle missing: %v", data)
	}
	l, _ := b[key].(map[string]any)
	return l
}

func TestLegacyBattleKeepsResolveEngine(t *testing.T) {
	data := battleReport(t, nil, 50, 40, 0)
	if data["engine"] != "resolve" {
		t.Fatalf("pack without combat block must use rules.Resolve, engine=%v", data["engine"])
	}
}

// CS-T03 through the mission: the defender's fortification kills attackers before round one.
func TestCombatModelFortificationInBattleReport(t *testing.T) {
	data := battleReport(t, combatPackParams, 20, 40, 1)
	if data["engine"] != "combat_v1" {
		t.Fatalf("engine id: %v", data["engine"])
	}
	if got := lossesOf(t, data, "attackerLosses")["rider"]; got != float64(20) {
		t.Fatalf("level 1 fortification kills 20 of 20 riders, got %v", got)
	}
	if data["won"] == true {
		t.Fatal("the attacker must not win")
	}
	// Without the fortification building the same attack reaches the rounds.
	data = battleReport(t, combatPackParams, 20, 40, 0)
	if rounds, _ := data["battle"].(map[string]any)["rounds"].([]any); len(rounds) == 0 {
		t.Fatalf("no fortification, yet no rounds were fought: %v", data["battle"])
	}
}

// A repeat run of the same state gives the same battle (determinism by input, no RNG).
func TestCombatModelRepeatRunIdentical(t *testing.T) {
	first := battleReport(t, combatPackParams, 60, 50, 0)
	second := battleReport(t, combatPackParams, 60, 50, 0)
	if !reflect.DeepEqual(first["battle"], second["battle"]) {
		t.Fatalf("battle differs between runs:\n%v\n%v", first["battle"], second["battle"])
	}
	if first["engine"] != "combat_v1" {
		t.Fatalf("engine id: %v", first["engine"])
	}
}

// The model also resolves neutral guards (battleNeutral).
func TestCombatModelNeutralBattle(t *testing.T) {
	e := newParamsEnv(t, combatPackParams)
	a := e.player("ivan")
	e.setUnits(a, map[string]int64{"spear": 40})
	x, y := e.location(a)
	var tx, ty int
	if err := e.s.DB.QueryRow(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id='den' AND neutral_level=1 ORDER BY (x-$2)^2+(y-$3)^2 LIMIT 1`, e.world, x, y).Scan(&tx, &ty); err != nil {
		t.Skip("no level-1 den on this seed")
	}
	m := e.mustCity(a, func(c game.PCtx, ci *game.City) (any, error) {
		return c.SendMission(ci, game.MissionRequest{Kind: "attack", X: tx, Y: ty, Units: map[string]int64{"spear": 40}})
	}).(*game.Mission)
	e.clk.Set(m.ArriveAt)
	e.processAll()
	reps, _ := e.pl(a, func(c game.PCtx) (any, error) { return c.Reports(0, 10) })
	rows := reps.([]game.ReportRow)
	if len(rows) != 1 || rows[0].Data["engine"] != "combat_v1" {
		t.Fatalf("neutral battle report: %+v", rows)
	}
}
