-- 0013_city_fields: field level and cell limit of a city, and cells bought with science (ML-M01, PROPOSED P-006, P-007, P-020).
-- A new city copies the level and cell limit of its map field when it is founded.
-- Existing cities and capitals get level 5 and 43 cells so no player loses cells (P-020).
ALTER TABLE cities
    ADD COLUMN field_level   INT NOT NULL DEFAULT 5 CHECK (field_level BETWEEN 1 AND 9),
    ADD COLUMN field_cells   INT NOT NULL DEFAULT 43 CHECK (field_cells >= 1),
    ADD COLUMN science_cells INT NOT NULL DEFAULT 0 CHECK (science_cells >= 0);

COMMENT ON COLUMN cities.field_level IS 'Highest city level of the map field the city stands on. Capital: unused.';
COMMENT ON COLUMN cities.field_cells IS 'Cell limit of the map field. Capital: unused.';
COMMENT ON COLUMN cities.science_cells IS 'Cells added by science expansion; they stack on top of the level and field limit.';
