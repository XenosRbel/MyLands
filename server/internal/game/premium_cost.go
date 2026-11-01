package game

import (
	"errors"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
)

// Premium units in a building cost (ML-M05): a premium-kind resource such as pearls is paid from the wallet
// of the account, not from the city stock (customer decision D-23). The city never holds them in mylands.

// splitPremium separates the premium-kind part of a cost from the resources of the city.
func (c *pctx) splitPremium(cost pack.Amounts) (res pack.Amounts, premium int64) {
	res = pack.Amounts{}
	for r, n := range cost {
		if rs := c.p.Resource(r); rs != nil && rs.Kind == "premium" {
			premium += n
			continue
		}
		res[r] = n
	}
	return res, premium
}

// premiumBalance is the wallet balance of the player account (0 without a wallet), cached per transaction.
func (c *pctx) premiumBalance() (int64, error) {
	if c.premiumBal != nil {
		return *c.premiumBal, nil
	}
	var b int64
	err := c.tx.QueryRow(c.ctx, `SELECT balance FROM premium_wallets WHERE account_id=$1 AND world_id=$2`, c.pl.AccountID, c.pl.WorldID).Scan(&b)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	c.premiumBal = &b
	return b, nil
}

// debitPremium takes n premium units from the wallet (reason service_spend).
func (c *pctx) debitPremium(n int64, ref string) error {
	walletID, err := c.walletID()
	if err != nil {
		return err
	}
	if err := c.requirePremium(walletID, n); err != nil {
		return err
	}
	c.premiumBal = nil
	_, err = c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref) VALUES ($1,$2,'service_spend',$3)`, walletID, -n, ref)
	return err
}

// refundPremium gives n premium units back to the wallet (reason refund).
func (c *pctx) refundPremium(n int64, ref string) error {
	if n <= 0 {
		return nil
	}
	walletID, err := c.walletID()
	if err != nil {
		return err
	}
	c.premiumBal = nil
	_, err = c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref) VALUES ($1,$2,'refund',$3)`, walletID, n, ref)
	return err
}
