package game_test

import "testing"

// T-042: the mini map of the kingdom window needs one row per kingdom, not one per tile.
func TestKingdomOverviewSummarisesTheWorld(t *testing.T) {
	e := newEnv(t)
	a := e.player("ko1")
	x, y := e.location(a)
	ov, err := e.s.KingdomOverview(ctx, e.s.DB, e.world)
	if err != nil {
		t.Fatal(err)
	}
	if ov.KingdomWidth != 9 || ov.KingdomHeight != 7 || ov.Cols != 2 || ov.Rows != 3 || len(ov.Cells) != 6 {
		t.Fatalf("overview %+v", ov)
	}
	kx, ky := x/9, y/7
	var home *int
	for i, c := range ov.Cells {
		if c.KX == kx && c.KY == ky {
			home = &i
		}
		if c.Terrain == "" {
			t.Fatalf("kingdom %d-%d has no terrain", c.KX, c.KY)
		}
	}
	if home == nil || len(ov.Cells[*home].Cities) != 1 || ov.Cells[*home].Cities[0].OwnerID != a.pid {
		t.Fatalf("home kingdom %d-%d: %+v", kx, ky, ov.Cells)
	}
	// the dominant terrain of the home kingdom, counted in SQL
	var want string
	e.s.DB.QueryRow(ctx, `SELECT terrain FROM tiles WHERE world_id=$1 AND x/9=$2 AND y/7=$3 GROUP BY terrain ORDER BY count(*) DESC, terrain LIMIT 1`, e.world, kx, ky).Scan(&want)
	if got := ov.Cells[*home].Terrain; got != want {
		t.Fatalf("terrain %q, want %q", got, want)
	}
}
