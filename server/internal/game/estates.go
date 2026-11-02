package game

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// spawnEstates inserts the outer estate sites of a world (ML-M02, PROPOSED P-041).
// Sites come from rules.EstateSiteAt, so the same seed gives the same sites. It returns the number inserted.
func (s *Service) spawnEstates(ctx context.Context, tx pgx.Tx, worldID int64, p *pack.Loaded, seed int64) (int, error) {
	if p.Params.Estates == nil || len(p.Estates) == 0 {
		return 0, nil
	}
	passable := []string{}
	for _, t := range p.Terrains {
		if t.Passable {
			passable = append(passable, t.ID)
		}
	}
	rows, err := tx.Query(ctx, `SELECT x, y FROM tiles WHERE world_id=$1 AND neutral_id IS NULL AND city_id IS NULL AND owner_player_id IS NULL AND terrain = ANY($2) ORDER BY x, y`, worldID, passable)
	if err != nil {
		return 0, err
	}
	type pos struct{ x, y int }
	var free []pos
	for rows.Next() {
		var q pos
		if err := rows.Scan(&q.x, &q.y); err != nil {
			rows.Close()
			return 0, err
		}
		free = append(free, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := s.Clock.Now()
	defs := map[string]*pack.EstateDef{}
	for i := range p.Estates {
		defs[p.Estates[i].ID] = &p.Estates[i]
	}
	var out [][]any
	for _, q := range free {
		site, ok := rules.EstateSiteAt(p.Params.Estates, p.Estates, seed, q.x, q.y)
		if !ok {
			continue
		}
		d := defs[site.DefID]
		var resource, tunnel any
		if len(d.ResourcePool) > 0 {
			resource = site.Resource
		}
		if d.Tunnel {
			tunnel = "closed"
		}
		out = append(out, []any{worldID, q.x, q.y, d.ID, site.Level, d.Hidden, now, now.Add(time.Duration(site.LifetimeSeconds) * time.Second), resource, now, tunnel})
	}
	if len(out) == 0 {
		return 0, nil
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"estates"},
		[]string{"world_id", "x", "y", "kind", "level", "hidden", "spawned_at", "expires_at", "resource_id", "stock_updated_at", "tunnel_state"}, pgx.CopyFromRows(out))
	if err != nil {
		return 0, err
	}
	return int(n), seedEstateStartBuildings(ctx, tx, worldID, p)
}

// seedEstateStartBuildings gives every live estate its start buildings (PROPOSED P-079). The rows belong to the
// estate, so they exist before anyone owns it. Start building i takes cell slot i in id order. A row that exists
// stays as it is, so a repeat changes nothing and never resets an upgrade.
func seedEstateStartBuildings(ctx context.Context, tx pgx.Tx, worldID int64, p *pack.Loaded) error {
	for i := range p.Estates {
		d := &p.Estates[i]
		ids := make([]string, 0, len(d.StartBuildings))
		for id := range d.StartBuildings {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for slot, id := range ids {
			if _, err := tx.Exec(ctx, `INSERT INTO estate_buildings(estate_id, cell_index, building_id, level)
				SELECT id, $3, $4, $5 FROM estates WHERE world_id=$1 AND kind=$2 AND status='active'
				ON CONFLICT DO NOTHING`, worldID, d.ID, slot, id, d.StartBuildings[id]); err != nil {
				return err
			}
		}
	}
	return nil
}

// BackfillEstateStartBuildings repairs a world whose estates appeared before the start buildings existed.
// It is idempotent and runs at server start next to BackfillEstates.
func (s *Service) BackfillEstateStartBuildings(ctx context.Context, worldID int64) error {
	return s.InTx(ctx, func(tx pgx.Tx) error {
		p, err := s.Pack(ctx, tx, worldID)
		if err != nil {
			return err
		}
		return seedEstateStartBuildings(ctx, tx, worldID, p)
	})
}

// BackfillEstates spawns the sites of a world that has none yet, for example a world created before
// the estates existed. A world that ever had an estate is left alone, so a re-run changes nothing.
func (s *Service) BackfillEstates(ctx context.Context, worldID int64) (int, error) {
	var n int
	err := s.InTx(ctx, func(tx pgx.Tx) error {
		var seed int64
		if err := tx.QueryRow(ctx, `SELECT seed FROM worlds WHERE id=$1 FOR UPDATE`, worldID).Scan(&seed); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM estates WHERE world_id=$1`, worldID).Scan(&have); err != nil {
			return err
		}
		if have > 0 {
			return nil
		}
		p, err := s.Pack(ctx, tx, worldID)
		if err != nil {
			return err
		}
		n, err = s.spawnEstates(ctx, tx, worldID, p, seed)
		return err
	})
	return n, err
}
