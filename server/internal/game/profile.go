package game

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
)

// ProfileSelection is the server profile chosen for a new world (ML-D08, ML-M19).
// An empty ID selects the pack default profile. Bonuses multiply profile values.
type ProfileSelection struct {
	ID      string
	Bonuses map[string]float64
}

// Profile parameter ids read by the engine. Names of profiles are never read.
const (
	paramBuildSpeed = "build_speed_multiplier"
	paramTrainSpeed = "train_speed_multiplier"
)

// CreateWorldWithProfile is CreateWorld plus a resolved server profile (R-PROFILE-1).
// A nil selection creates a world without a profile.
func (s *Service) CreateWorldWithProfile(ctx context.Context, slug, name string, p *pack.Loaded, seed int64, speed float64, sel *ProfileSelection) (int64, error) {
	return s.createWorld(ctx, slug, name, p, seed, speed, sel)
}

// EnsureWorldWithProfile is EnsureWorld with a profile selection used only on creation.
func (s *Service) EnsureWorldWithProfile(ctx context.Context, slug, name string, p *pack.Loaded, seed int64, speed float64, sel *ProfileSelection) (int64, error) {
	var id int64
	err := s.DB.QueryRow(ctx, `SELECT id FROM worlds WHERE slug=$1`, slug).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	return s.createWorld(ctx, slug, name, p, seed, speed, sel)
}

// resolveSelection validates the selection against the pack before any row is written.
func resolveSelection(p *pack.Loaded, sel *ProfileSelection) (*pack.ResolvedProfile, error) {
	if sel == nil {
		return nil, nil
	}
	rp, err := p.ResolveProfile(sel.ID, sel.Bonuses)
	if err != nil {
		return nil, invalid("server profile: %v", err)
	}
	return &rp, nil
}

// storeProfile writes worlds.profile_id and the bonus rows inside the world transaction.
func storeProfile(ctx context.Context, tx pgx.Tx, worldID int64, rp *pack.ResolvedProfile, bonuses map[string]float64) error {
	var pid int64
	if err := tx.QueryRow(ctx, `INSERT INTO server_profiles(code, name) VALUES ($1,$1)
		ON CONFLICT (code) DO UPDATE SET code=EXCLUDED.code RETURNING id`, rp.ID).Scan(&pid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE worlds SET profile_id=$2 WHERE id=$1`, worldID, pid); err != nil {
		return err
	}
	for k, b := range bonuses {
		if _, err := tx.Exec(ctx, `INSERT INTO world_profile_bonuses(world_id, param_id, multiplier) VALUES ($1,$2,$3)`, worldID, k, b); err != nil {
			return err
		}
	}
	return nil
}

// worldProfile loads the profile of a world and resolves it against the pinned pack.
// It returns nil for a world without a profile, so legacy worlds behave as before.
func (s *Service) worldProfile(ctx context.Context, q querier, worldID int64, p *pack.Loaded) (*pack.ResolvedProfile, error) {
	var code *string
	if err := q.QueryRow(ctx, `SELECT sp.code FROM worlds w LEFT JOIN server_profiles sp ON sp.id=w.profile_id WHERE w.id=$1`, worldID).Scan(&code); err != nil {
		return nil, err
	}
	if code == nil {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT param_id, multiplier::float8 FROM world_profile_bonuses WHERE world_id=$1`, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bonuses := map[string]float64{}
	for rows.Next() {
		var k string
		var v float64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		bonuses[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rp, err := p.ResolveProfile(*code, bonuses)
	if err != nil {
		return nil, err
	}
	return &rp, nil
}

// profileSpeed returns the world speed times a profile speed multiplier (1 when absent).
func (c *pctx) profileSpeed(param string) float64 {
	if c.prof != nil {
		if m, ok := c.prof.Params[param]; ok {
			return c.worldSpeed() * m
		}
	}
	return c.worldSpeed()
}
