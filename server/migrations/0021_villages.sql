-- 0021_villages: buildings of the villages of a city (ML-M02 slice 14, PROPOSED P-064, P-067, P-068, P-076).
-- A village belongs to one city. Its cells are not stored: the pack (params.villages.cells) gives the kind of each cell.
-- durability is the stored value. While decay_since is set, the real value is lower; the engine folds it in lazily.
-- A building at 0 percent does not exist: its row is deleted.
CREATE TABLE village_buildings (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    city_id     BIGINT NOT NULL REFERENCES cities(id) ON DELETE CASCADE,
    village     SMALLINT NOT NULL CHECK (village >= 0),
    cell        SMALLINT NOT NULL CHECK (cell >= 0),
    building_id TEXT NOT NULL CHECK (building_id ~ '^[a-z][a-z0-9_.]{0,63}$'),
    level       INT NOT NULL CHECK (level >= 1),
    durability  SMALLINT NOT NULL DEFAULT 100 CHECK (durability BETWEEN 1 AND 100),
    decay_since TIMESTAMPTZ,
    UNIQUE (city_id, village, cell)
);

-- A village job is a build, an upgrade or a repair of one village cell. It never holds a city cell.
ALTER TABLE jobs ADD COLUMN village SMALLINT CHECK (village IS NULL OR village >= 0);
ALTER TABLE jobs ADD COLUMN village_cell SMALLINT CHECK (village_cell IS NULL OR village_cell >= 0);
ALTER TABLE jobs ADD COLUMN repair BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE jobs ADD CONSTRAINT jobs_village_pair CHECK ((village IS NULL) = (village_cell IS NULL));
ALTER TABLE jobs ADD CONSTRAINT jobs_village_build CHECK (village IS NULL OR (kind = 'build' AND cell_index IS NULL));
ALTER TABLE jobs ADD CONSTRAINT jobs_repair_in_village CHECK (NOT repair OR village IS NOT NULL);
CREATE UNIQUE INDEX jobs_village_cell_reserved ON jobs(city_id, village, village_cell) WHERE status = 'queued' AND village IS NOT NULL;

COMMENT ON COLUMN village_buildings.durability IS 'Stored durability 1..100. Real value = this minus the decay since decay_since (rules.Durability).';
COMMENT ON COLUMN village_buildings.decay_since IS 'Since when the closed gate wears the building down. NULL = no decay now.';
COMMENT ON COLUMN jobs.village IS 'Village index for a job on a village cell. NULL for city jobs.';
