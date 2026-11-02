-- 0020_job_cell: the cell chosen for a new building (ML-M01, customer request: the player selects the cell).
-- The cell is reserved while the build job is queued. The partial unique index keeps one queued job per cell.
ALTER TABLE jobs ADD COLUMN cell_index INT CHECK (cell_index IS NULL OR cell_index >= 0);
CREATE UNIQUE INDEX jobs_cell_reserved ON jobs(city_id, cell_index) WHERE status = 'queued' AND kind = 'build' AND cell_index IS NOT NULL;

COMMENT ON COLUMN jobs.cell_index IS 'City cell reserved for a new building while the build job is queued. NULL for upgrades, research, training and packs without cell rules.';
