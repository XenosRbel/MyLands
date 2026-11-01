package game

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
	"realmforge/server/internal/rules"
)

// The Terraformer frees one dead cell of a city (ML-M01, GAME_RULES R-CITY-9, PROPOSED P-063, customer CW-10).
// The time is the table effect terraformSeconds of the pack building named by cityLayout.terraformBuilding at its
// level, divided by the world speed. There is no resource price per operation. One operation runs per city.

// TerraformResult describes a started operation.
type TerraformResult struct {
	CellIndex int       `json:"cellIndex"`
	Until     time.Time `json:"until"`
}

// Terraform starts freeing the lowest dead cell of the city.
func (c *pctx) Terraform(ci *City) (*TerraformResult, error) {
	l := c.p.Params.CityLayout
	if l == nil || l.TerraformBuilding == "" {
		return nil, rule("terraform_unavailable", "this pack has no terraforming")
	}
	level := ci.Buildings[l.TerraformBuilding]
	if level < 1 {
		return nil, rule("terraformer_required", "build the terraformer first")
	}
	secs, ok := rules.TableEffect(c.p, l.TerraformBuilding, level, "terraformSeconds", c.pl.Race, c.prof)
	if !ok || secs <= 0 {
		return nil, rule("terraform_unavailable", "the terraformer level has no terraform time")
	}
	var busy int
	if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM city_cells WHERE city_id=$1 AND terraform_until IS NOT NULL`, ci.ID).Scan(&busy); err != nil {
		return nil, err
	}
	if busy > 0 {
		return nil, rule("terraform_busy", "an operation is already running in this city")
	}
	var cellID int64
	var idx int
	err := c.tx.QueryRow(c.ctx, `SELECT id, cell_index FROM city_cells WHERE city_id=$1 AND obstacle_kind='dead' AND terraform_until IS NULL ORDER BY cell_index LIMIT 1 FOR UPDATE`, ci.ID).Scan(&cellID, &idx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, rule("no_dead_cell", "this city has no dead cell")
	}
	if err != nil {
		return nil, err
	}
	until := c.now.Add(time.Duration(rules.DurationAt(pack.Duration{BaseSeconds: int(secs), Growth: 1}, 1, 1, c.worldSpeed())) * time.Second)
	if _, err := c.tx.Exec(c.ctx, `UPDATE city_cells SET terraform_until=$2 WHERE id=$1`, cellID, until); err != nil {
		if pgCode(err) == "23505" { // another operation won the race for this city
			return nil, rule("terraform_busy", "an operation is already running in this city")
		}
		return nil, err
	}
	if err := schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "terraform", cellID, until); err != nil {
		return nil, err
	}
	return &TerraformResult{CellIndex: idx, Until: until}, nil
}

// completeTerraform ends an operation when its time has come (event handler, idempotent).
func (c *pctx) completeTerraform(cellID int64) error {
	var cityID int64
	var until *time.Time
	var dead bool
	err := c.tx.QueryRow(c.ctx, `SELECT city_id, terraform_until, obstacle_kind IS NOT NULL FROM city_cells WHERE id=$1 FOR UPDATE`, cellID).Scan(&cityID, &until, &dead)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ci := c.city(cityID)
	if ci == nil || until == nil || until.After(c.now) || !dead { // a deleted city, an operation already done or one not yet due
		return nil
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE city_cells SET obstacle_kind=NULL, terraform_until=NULL WHERE id=$1`, cellID); err != nil {
		return err
	}
	return notify(c.ctx, c.tx, c.pl.ID, "terraform_done", map[string]any{"cityId": cityID, "cell": fmt.Sprint(cellID)})
}
