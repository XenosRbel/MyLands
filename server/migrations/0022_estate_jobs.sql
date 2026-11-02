-- 0022_estate_jobs: build orders on the cells of an outer estate (ML-M02 slice 11, PROPOSED P-079..P-084).
-- The job belongs to a tenure (an ownership period), not to the estate: a new owner never meets the reservation of the
-- old one, and the tenure being closed tells that the order is dead. A city pays and holds the queue slot, as for villages.
ALTER TABLE jobs ADD COLUMN estate_tenure_id BIGINT REFERENCES estate_tenures(id);
ALTER TABLE jobs ADD COLUMN estate_cell SMALLINT CHECK (estate_cell IS NULL OR estate_cell >= 0);
ALTER TABLE jobs ADD CONSTRAINT jobs_estate_pair CHECK ((estate_tenure_id IS NULL) = (estate_cell IS NULL));
ALTER TABLE jobs ADD CONSTRAINT jobs_estate_build CHECK (estate_tenure_id IS NULL OR (kind = 'build' AND cell_index IS NULL AND village IS NULL AND NOT repair));
CREATE UNIQUE INDEX jobs_estate_cell_reserved ON jobs(estate_tenure_id, estate_cell) WHERE status = 'queued' AND estate_tenure_id IS NOT NULL;

COMMENT ON COLUMN jobs.estate_tenure_id IS 'Ownership period of the estate this build order belongs to. NULL for city and village jobs.';
COMMENT ON COLUMN jobs.estate_cell IS 'Cell slot of the estate under construction. Set together with estate_tenure_id.';
