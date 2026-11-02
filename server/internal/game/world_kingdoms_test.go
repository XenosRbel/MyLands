package game_test

import (
	"testing"
	"time"

	"realmforge/server/internal/game"
	"realmforge/server/internal/pack"
	"realmforge/server/internal/platform"
	"realmforge/server/internal/testutil"
)

// T-042, P-078: the My Lands world is 73 x 22 kingdoms of 9 x 7 fields. Creating it must stay cheap.
func TestMyLandsWorldHasTheKingdomMap(t *testing.T) {
	p, err := pack.LoadFile("../../../packs/mylands/pack.json")
	if err != nil {
		t.Fatal(err)
	}
	s := game.New(testutil.DB(t, "game"), platform.NewFakeClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)), testutil.Logger())
	began := time.Now()
	wid, err := s.CreateWorld(ctx, "kingdoms", "Kingdoms", p, 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	var n, maxX, maxY int
	if err := s.DB.QueryRow(ctx, `SELECT count(*), max(x), max(y) FROM tiles WHERE world_id=$1`, wid).Scan(&n, &maxX, &maxY); err != nil {
		t.Fatal(err)
	}
	if n != 73*9*22*7 || maxX != 73*9-1 || maxY != 22*7-1 {
		t.Fatalf("%d tiles, max %d:%d", n, maxX, maxY)
	}
	if took > 30*time.Second {
		t.Fatalf("creating the world took %v", took)
	}
	t.Logf("world with %d tiles created in %v", n, took)
}
