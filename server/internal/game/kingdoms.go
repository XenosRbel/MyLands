package game

// KingdomCity is a city on the kingdom mini map.
type KingdomCity struct {
	X       int    `json:"x"`
	Y       int    `json:"y"`
	OwnerID int64  `json:"ownerId"`
	Race    string `json:"race"`
}

// KingdomCell summarises one kingdom: its dominant terrain and its cities.
type KingdomCell struct {
	KX      int           `json:"kx"`
	KY      int           `json:"ky"`
	Terrain string        `json:"terrain"`
	Cities  []KingdomCity `json:"cities,omitempty"`
}

// KingdomOverviewView is the whole world cut into kingdoms (T-042, P-077, P-078).
type KingdomOverviewView struct {
	KingdomWidth  int           `json:"kingdomWidth"`
	KingdomHeight int           `json:"kingdomHeight"`
	Cols          int           `json:"cols"`
	Rows          int           `json:"rows"`
	Cells         []KingdomCell `json:"cells"`
}

// KingdomOverview returns one row per kingdom instead of one per tile, so the mini map stays small in a world of
// 100 000 tiles. A pack without geometry uses kingdoms of 9 x 7 fields.
func (s *Service) KingdomOverview(ctx contextT, q querier, worldID int64) (*KingdomOverviewView, error) {
	p, err := s.Pack(ctx, q, worldID)
	if err != nil {
		return nil, err
	}
	kw, kh := 9, 7
	if g := p.Geometry; g != nil {
		kw, kh = g.KingdomWidth, g.KingdomHeight
	}
	cols, rows := (p.Params.MapWidth+kw-1)/kw, (p.Params.MapHeight+kh-1)/kh
	ov := &KingdomOverviewView{KingdomWidth: kw, KingdomHeight: kh, Cols: cols, Rows: rows, Cells: make([]KingdomCell, 0, cols*rows)}
	for ky := 0; ky < rows; ky++ {
		for kx := 0; kx < cols; kx++ {
			ov.Cells = append(ov.Cells, KingdomCell{KX: kx, KY: ky})
		}
	}
	best := make([]int, len(ov.Cells))
	trs, err := q.Query(ctx, `SELECT x/$2, y/$3, terrain, count(*) FROM tiles WHERE world_id=$1 GROUP BY 1,2,3 ORDER BY 1,2,3`, worldID, kw, kh)
	if err != nil {
		return nil, err
	}
	defer trs.Close()
	for trs.Next() { // terrains come in id order, so a tie keeps the smaller id
		var kx, ky, n int
		var terrain string
		if err := trs.Scan(&kx, &ky, &terrain, &n); err != nil {
			return nil, err
		}
		if i := ky*cols + kx; i >= 0 && i < len(ov.Cells) && n > best[i] {
			best[i], ov.Cells[i].Terrain = n, terrain
		}
	}
	if err := trs.Err(); err != nil {
		return nil, err
	}
	trs.Close()
	crs, err := q.Query(ctx, `SELECT t.x, t.y, p.id, p.race_id FROM tiles t JOIN cities c ON c.id=t.city_id JOIN players p ON p.id=c.player_id
		WHERE t.world_id=$1 AND c.deleted_at IS NULL ORDER BY t.y, t.x`, worldID)
	if err != nil {
		return nil, err
	}
	defer crs.Close()
	for crs.Next() {
		var c KingdomCity
		if err := crs.Scan(&c.X, &c.Y, &c.OwnerID, &c.Race); err != nil {
			return nil, err
		}
		if i := (c.Y/kh)*cols + c.X/kw; i >= 0 && i < len(ov.Cells) {
			ov.Cells[i].Cities = append(ov.Cells[i].Cities, c)
		}
	}
	return ov, crs.Err()
}
