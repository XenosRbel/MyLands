package game

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
)

// City gates protect and release (T-037, GAME_RULES R-CITY-4, PROPOSED P-056) when params.gate.protects is set.
//
//   - A city is attackable while its gate is open or closing. A closed or opening gate protects it.
//   - A combat mission (attack) or a city founding (settle) needs the gate of the sending city open or closing.
//   - Scouting, transport and reinforcements need no open gate.

func gateProtects(p *pack.Loaded) bool { return p.Params.Gate != nil && p.Params.Gate.Protects }

// effectiveGate applies a transition whose time has come but whose event has not run yet.
func effectiveGate(state string, changesAt *time.Time, now time.Time) string {
	if changesAt == nil || changesAt.After(now) {
		return state
	}
	switch state {
	case "opening":
		return "open"
	case "closing":
		return "closed"
	}
	return state
}

// gateAllowsAttack tells whether a gate state lets an attack hit the city.
func gateAllowsAttack(p *pack.Loaded, state string) bool {
	return !gateProtects(p) || state == "open" || state == "closing"
}

// checkGates enforces the gate rules when a mission is dispatched.
func (c *pctx) checkGates(from *City, kind string, targetCity *int64) error {
	if !gateProtects(c.p) {
		return nil
	}
	if (kind == "attack" || kind == "settle") && !gateAllowsAttack(c.p, effectiveGate(from.GateState, from.GateChangesAt, c.now)) {
		return rule("gate_closed", "open the gate of your city first")
	}
	if kind == "attack" && targetCity != nil {
		var state string
		var changes *time.Time
		err := c.tx.QueryRow(c.ctx, `SELECT gate_state, gate_changes_at FROM cities WHERE id=$1 AND deleted_at IS NULL`, *targetCity).Scan(&state, &changes)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !gateAllowsAttack(c.p, effectiveGate(state, changes, c.now)) {
			return rule("target_gate_closed", "the gate of the target city is closed")
		}
	}
	return nil
}
