-- 0019_terraform: the Terraformer frees a dead cell after a time (ML-M01, PROPOSED P-063, customer CW-10).
-- terraform_until marks the dead cell under operation. One operation per city is enforced by the unique index.
ALTER TABLE city_cells ADD COLUMN terraform_until TIMESTAMPTZ;
ALTER TABLE city_cells ADD CONSTRAINT city_cells_terraform_dead CHECK (terraform_until IS NULL OR obstacle_kind = 'dead');
CREATE UNIQUE INDEX city_cells_one_terraform ON city_cells(city_id) WHERE terraform_until IS NOT NULL;

COMMENT ON COLUMN city_cells.terraform_until IS 'End of the terraform operation on this dead cell. NULL: no operation. The game event terraform (ref = city_cells.id) completes it.';
