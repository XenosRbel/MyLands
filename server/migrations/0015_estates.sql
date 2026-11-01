-- 0015_estates: outer estates (ML-M02, PROPOSED P-034..P-052).
-- tiles.owner_player_id stays the only truth of ownership. An estate has its own lifecycle and history.
-- Lock order extension: players -> cities -> missions -> heroes -> tiles -> estates -> stationed missions -> estate_tenures.

CREATE TABLE estates (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    world_id         BIGINT NOT NULL REFERENCES worlds(id),
    x                INT NOT NULL,
    y                INT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_.]{0,63}$'),   -- a pack estate id
    level            INT NOT NULL DEFAULT 1 CHECK (level >= 1),
    hidden           BOOLEAN NOT NULL DEFAULT false,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'ended')),
    ended_at         TIMESTAMPTZ,
    spawned_at       TIMESTAMPTZ NOT NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    resource_id      TEXT,                                                      -- chosen resource of a random-resource estate
    stock            JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(stock) = 'object'),   -- resourceId -> milli units
    stock_updated_at TIMESTAMPTZ NOT NULL,                                      -- own production clock
    reserve          JSONB CHECK (reserve IS NULL OR jsonb_typeof(reserve) = 'object'),
    tunnel_state     TEXT,
    tunnel_changes_at TIMESTAMPTZ,
    last_entry_at    TIMESTAMPTZ,
    renewals         INT NOT NULL DEFAULT 0 CHECK (renewals >= 0),
    FOREIGN KEY (world_id, x, y) REFERENCES tiles(world_id, x, y),
    CHECK ((status = 'ended') = (ended_at IS NOT NULL)),
    CHECK (expires_at > spawned_at),
    CHECK (
        (tunnel_state IS NULL AND tunnel_changes_at IS NULL)
        OR (tunnel_state IN ('open', 'closed') AND tunnel_changes_at IS NULL)
        OR (tunnel_state IN ('opening', 'closing') AND tunnel_changes_at IS NOT NULL)
    )
);
-- One live estate per tile; an ended estate frees the tile.
CREATE UNIQUE INDEX estates_live_tile ON estates(world_id, x, y) WHERE status = 'active';
CREATE INDEX estates_expiry ON estates(world_id, expires_at) WHERE status = 'active';

-- One row per ownership period. Its id is the ref of the owner's estate_expire event.
CREATE TABLE estate_tenures (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    estate_id   BIGINT NOT NULL REFERENCES estates(id),
    player_id   BIGINT NOT NULL REFERENCES players(id),
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ,
    end_reason  TEXT CHECK (end_reason IN ('captured', 'abandoned', 'expired', 'relocated')),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);
CREATE UNIQUE INDEX estate_tenures_open ON estate_tenures(estate_id) WHERE ended_at IS NULL;
CREATE INDEX estate_tenures_player ON estate_tenures(player_id);

-- A hidden estate is visible only to players who found it.
CREATE TABLE estate_discoveries (
    estate_id     BIGINT NOT NULL REFERENCES estates(id),
    player_id     BIGINT NOT NULL REFERENCES players(id),
    discovered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (estate_id, player_id)
);
CREATE INDEX estate_discoveries_player ON estate_discoveries(player_id);
