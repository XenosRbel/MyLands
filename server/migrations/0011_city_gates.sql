-- 0011_city_gates: authoritative city gate transitions (T-037).
ALTER TABLE cities
    ADD COLUMN gate_state TEXT NOT NULL DEFAULT 'closed',
    ADD COLUMN gate_changes_at TIMESTAMPTZ;

ALTER TABLE cities ADD CONSTRAINT cities_gate_state_check CHECK (
    (gate_state IN ('open', 'closed') AND gate_changes_at IS NULL)
    OR
    (gate_state IN ('opening', 'closing') AND gate_changes_at IS NOT NULL)
);

COMMENT ON COLUMN cities.gate_state IS 'Stable or transitional server-authoritative gate state.';
COMMENT ON COLUMN cities.gate_changes_at IS 'Completion time for opening or closing, otherwise NULL.';
