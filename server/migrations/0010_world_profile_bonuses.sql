-- 0010_world_profile_bonuses: validated bonus multipliers of the server profile of a world (ML-M19).
-- worlds.profile_id (0002) holds the profile. This table holds the bonuses chosen at world creation.
CREATE TABLE world_profile_bonuses (
    world_id    BIGINT NOT NULL REFERENCES worlds(id) ON DELETE CASCADE,
    param_id    TEXT   NOT NULL CHECK (param_id ~ '^[a-z][a-z0-9_.]{1,63}$'),
    multiplier  NUMERIC(14,4) NOT NULL CHECK (multiplier > 0),
    PRIMARY KEY (world_id, param_id)
);
COMMENT ON TABLE world_profile_bonuses IS 'Bonus multiplier per world and profile parameter. The range is checked against pack paramDefs at world creation.';
