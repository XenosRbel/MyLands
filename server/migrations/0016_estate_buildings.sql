-- 0016_estate_buildings: buildings on the cells of an outer estate (ML-M02, PROPOSED P-044, P-045).
-- The rows belong to the estate, not to a player: a captor inherits the buildings, damaged by one level.
-- This table is the truth itself, unlike city_buildings which mirrors cities.buildings.
CREATE TABLE estate_buildings (
    estate_id   BIGINT NOT NULL REFERENCES estates(id),
    cell_index  INT NOT NULL CHECK (cell_index >= 0),
    building_id TEXT NOT NULL CHECK (building_id ~ '^[a-z][a-z0-9_.]{0,63}$'),
    level       INT NOT NULL CHECK (level >= 1),
    PRIMARY KEY (estate_id, cell_index)
);
CREATE INDEX estate_buildings_building ON estate_buildings(estate_id, building_id);
