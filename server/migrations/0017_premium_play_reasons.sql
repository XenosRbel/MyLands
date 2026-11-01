-- 0017_premium_play_reasons: the game credits pearls for play (customer decisions D-23, D-24, risk R-02 accepted).
-- estate_yield: Salt Lake and Grail production collected by the owner (ML-M02).
-- ruin_reward: 100 pearls for a won Ruin (reserved for the Ruins card, ML-M04).
-- Both are credits. Spending keeps using service_spend. Payments stay mock.
ALTER TABLE premium_ledger DROP CONSTRAINT premium_ledger_reason_check;
ALTER TABLE premium_ledger DROP CONSTRAINT premium_ledger_check;

ALTER TABLE premium_ledger ADD CONSTRAINT premium_ledger_reason_check
    CHECK (reason IN ('purchase','service_spend','refund','admin_grant','admin_revoke','estate_yield','ruin_reward'));
ALTER TABLE premium_ledger ADD CONSTRAINT premium_ledger_check
    CHECK ((reason IN ('purchase','refund','admin_grant','estate_yield','ruin_reward') AND delta > 0)
        OR (reason IN ('service_spend','admin_revoke') AND delta < 0));
