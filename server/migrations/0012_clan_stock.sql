-- 0012_clan_stock (ML-M08b): clan warehouse stock and its append-only ledger.
-- Append-only. Plunder burned at a defender who belongs to a clan with a warehouse is credited here (S-35, SOC-011).
-- Warehouse capacity per building level is UNKNOWN: there is no capacity column and no database limit.
-- ON DELETE RESTRICT: a clan with stock or ledger rows cannot be deleted by accident. Clans are disbanded, not deleted.

CREATE TABLE clan_stock (
    clan_id     BIGINT NOT NULL REFERENCES clans(id) ON DELETE RESTRICT,
    resource_id TEXT   NOT NULL CHECK (resource_id <> ''),
    amount      BIGINT NOT NULL CHECK (amount >= 0),  -- whole units
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (clan_id, resource_id)
);
COMMENT ON TABLE clan_stock IS 'Clan warehouse stock, whole units per resource. Written only together with clan_stock_ledger. Capacity is UNKNOWN (no cap).';

CREATE TABLE clan_stock_ledger (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    clan_id     BIGINT NOT NULL REFERENCES clans(id) ON DELETE RESTRICT,
    resource_id TEXT   NOT NULL CHECK (resource_id <> ''),
    delta       BIGINT NOT NULL CHECK (delta <> 0),   -- +credit / -debit, whole units
    reason      TEXT   NOT NULL CHECK (reason <> ''),  -- e.g. plunder_burn
    ref         TEXT   NOT NULL CHECK (ref <> ''),     -- e.g. mission:ID
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- One credit per (clan, resource, reason, ref): a replayed event cannot credit twice.
CREATE UNIQUE INDEX clan_stock_ledger_once ON clan_stock_ledger(clan_id, resource_id, reason, ref);
COMMENT ON TABLE clan_stock_ledger IS 'Append-only. For each (clan_id, resource_id) the sum of delta equals clan_stock.amount.';

CREATE FUNCTION clan_stock_ledger_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END $$;
CREATE TRIGGER clan_stock_ledger_immutable BEFORE UPDATE OR DELETE ON clan_stock_ledger
    FOR EACH ROW EXECUTE FUNCTION clan_stock_ledger_append_only();
CREATE TRIGGER clan_stock_ledger_no_truncate BEFORE TRUNCATE ON clan_stock_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION clan_stock_ledger_append_only();
