package game

import (
	"sort"

	"realmforge/server/internal/pack"
)

// clanHasWarehouse is the ONLY place that defines "the clan has a warehouse" (ML-M08b).
// PROPOSED: no clan warehouse building exists in the pack or the database yet
// (SOC-011 says the head builds it in a Pit), so the clan owns at least one castle.
// Warehouse capacity per building level is UNKNOWN: clan_stock has no cap.
func (c *pctx) clanHasWarehouse(clanID int64) (bool, error) {
	var ok bool
	err := c.tx.QueryRow(c.ctx, `SELECT EXISTS (SELECT 1 FROM clan_castles k JOIN clans cl ON cl.id=k.clan_id
		WHERE k.clan_id=$1 AND cl.disbanded_at IS NULL)`, clanID).Scan(&ok)
	return ok, err
}

// creditClanWarehouse credits whole units to the clan warehouse of the player in this
// transaction (the defender) and writes clan_stock_ledger. It does nothing without a
// clan or a warehouse, so the amount stays burned. One ledger row per (clan, resource,
// reason, ref) makes a replay a no-op. Call it after every other lock is taken.
func (c *pctx) creditClanWarehouse(a pack.Amounts, reason, ref string) error {
	if c.pl.AllianceID == nil {
		return nil
	}
	clan := *c.pl.AllianceID
	if ok, err := c.clanHasWarehouse(clan); err != nil || !ok {
		return err
	}
	res := make([]string, 0, len(a))
	for r, n := range a {
		if n > 0 {
			res = append(res, r)
		}
	}
	sort.Strings(res) // fixed order: concurrent credits to one clan lock rows in the same order
	for _, r := range res {
		if _, err := c.tx.Exec(c.ctx, `WITH l AS (
			INSERT INTO clan_stock_ledger(clan_id, resource_id, delta, reason, ref, created_at) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (clan_id, resource_id, reason, ref) DO NOTHING RETURNING delta)
			INSERT INTO clan_stock(clan_id, resource_id, amount, updated_at) SELECT $1,$2,delta,$6 FROM l
			ON CONFLICT (clan_id, resource_id) DO UPDATE SET amount = clan_stock.amount + EXCLUDED.amount, updated_at = EXCLUDED.updated_at`,
			clan, r, a[r], reason, ref, c.now); err != nil {
			return err
		}
	}
	return nil
}
