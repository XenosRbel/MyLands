-- 0018_cell_kinds: deposit and dead cells of a city (ML-M01, PROPOSED P-058..P-062, customer decisions D-26, CW-08, CW-10).
-- A cell is plain, a deposit cell (deposit = a resource id) or dead (obstacle_kind = 'dead'). Never both.
-- cells_rolled marks that the quotas were rolled for the city. Existing cities roll lazily at their next use.
ALTER TABLE city_cells ADD COLUMN deposit TEXT CHECK (deposit IS NULL OR deposit ~ '^[a-z][a-z0-9_.]{0,63}$');
ALTER TABLE city_cells ADD CONSTRAINT city_cells_deposit_or_dead CHECK (deposit IS NULL OR obstacle_kind IS NULL);
ALTER TABLE cities ADD COLUMN cells_rolled BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN city_cells.deposit IS 'Resource id of the deposit on this cell, or NULL. A deposit building stands only on a matching deposit cell.';
COMMENT ON COLUMN cities.cells_rolled IS 'True once the deposit and dead cells of this city were rolled from the pack quotas.';
