package game

import (
	"errors"
	"fmt"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// ExpandCity buys one more building cell for a non-capital city (ML-M01, GAME_RULES R-CITY-5).
// The cost is pooled over all cities of the player: the issuing city pays first (PROPOSED P-012).
// Cells come from city_cells rows, which save() creates from the new science_cells value.
func (c *pctx) ExpandCity(ci *City) (*CityView, error) {
	l := c.p.Params.CityLayout
	if l == nil || len(l.ExpandCost) == 0 {
		return nil, rule("expansion_not_available", "this pack has no city expansion")
	}
	if ci.IsCapital {
		return nil, rule("cells_at_maximum", "the capital cannot be expanded")
	}
	cells, err := c.cellCount(ci)
	if err != nil {
		return nil, err
	}
	// shortcut: the unlock is always true until the sciences exist (ML-D05, P-013).
	if _, err := rules.ExpandCell(l, cells, true); err != nil {
		switch {
		case errors.Is(err, rules.ErrCellsAtMaximum):
			return nil, rule("cells_at_maximum", "the city has the maximum number of cells")
		case errors.Is(err, rules.ErrExpansionLocked):
			return nil, rule("expansion_locked", "city expansion is not unlocked")
		}
		return nil, err
	}
	if err := c.spendPooled(ci, pack.Amounts(l.ExpandCost), "city_expand", fmt.Sprintf("city:%d", ci.ID)); err != nil {
		return nil, err
	}
	ci.ScienceCells++
	return c.View(ci)
}

// spendPooled pays cost from the cities of the player in this order: first, then the others by ID.
// It spends nothing when the whole pool is too small.
func (c *pctx) spendPooled(first *City, cost pack.Amounts, reason, ref string) error {
	order := []*City{first}
	for _, o := range c.cities {
		if o != first {
			order = append(order, o)
		}
	}
	have := pack.Amounts{}
	for _, o := range order {
		for r, n := range rules.Whole(o.Res) {
			have[r] += n
		}
	}
	missing := pack.Amounts{}
	for r, need := range cost {
		if have[r] < need {
			missing[r] = need - have[r]
		}
	}
	if len(missing) > 0 {
		e := rule("insufficient_resources", "not enough resources")
		e.Details = map[string]any{"missing": missing}
		return e
	}
	for _, r := range sortedAmountKeys(cost) {
		need := cost[r]
		for _, o := range order {
			take := min(need, rules.Whole(o.Res)[r])
			if take <= 0 {
				continue
			}
			if err := c.spend(o, pack.Amounts{r: take}, reason, ref); err != nil {
				return err
			}
			if need -= take; need == 0 {
				break
			}
		}
	}
	return nil
}

func sortedAmountKeys(a pack.Amounts) []string {
	keys := make([]string, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ { // few keys: insertion sort keeps the order deterministic
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
