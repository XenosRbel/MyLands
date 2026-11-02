-- 0014_city_deleted_at: soft delete of a city (ML-M01, PROPOSED P-021).
-- A hard DELETE is impossible: resource_ledger, jobs, missions and other tables reference cities(id)
-- and the ledger is append-only. The row stays; the engine ignores rows with deleted_at set.
ALTER TABLE cities ADD COLUMN deleted_at TIMESTAMPTZ;

-- The capital can never be deleted.
ALTER TABLE cities ADD CONSTRAINT cities_capital_not_deleted CHECK (deleted_at IS NULL OR NOT is_capital);

-- A deleted city frees its tile: only live cities compete for a position.
ALTER TABLE cities DROP CONSTRAINT cities_world_id_x_y_key;
CREATE UNIQUE INDEX cities_live_tile ON cities(world_id, x, y) WHERE deleted_at IS NULL;

COMMENT ON COLUMN cities.deleted_at IS 'Soft delete time. Every reader of live cities must filter deleted_at IS NULL.';
