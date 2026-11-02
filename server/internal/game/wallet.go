package game

import (
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"realmforge/server/internal/pack"
)

// Pearl (CHZH) wallet and paid services. GAME_RULES R-PAY-1..8.
// The wallet belongs to the account on one world. Its balance changes only through
// premium_ledger inserts (DB trigger). Locks: players -> wallet (inside the ledger trigger).

// WalletView is the wallet read model.
type WalletView struct {
	Balance  int64          `json:"balance"`
	Provider string         `json:"provider"` // payments are always the mock provider
	Payments []PaymentOrder `json:"payments"`
}

// Wallet returns the balance of the player's account on this world. It creates no row.
func (c *pctx) Wallet() (*WalletView, error) {
	v := &WalletView{Provider: mockProvider, Payments: []PaymentOrder{}}
	err := c.tx.QueryRow(c.ctx, `SELECT balance FROM premium_wallets WHERE account_id=$1 AND world_id=$2`,
		c.pl.AccountID, c.pl.WorldID).Scan(&v.Balance)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	rows, err := c.tx.Query(c.ctx, `SELECT `+orderCols+` FROM payment_orders o
		JOIN premium_wallets w ON w.id=o.wallet_id WHERE w.account_id=$1 AND w.world_id=$2 ORDER BY o.id DESC LIMIT 20`,
		c.pl.AccountID, c.pl.WorldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		v.Payments = append(v.Payments, *o)
	}
	return v, rows.Err()
}

// walletID returns the wallet of the player's account, creating it on first use.
func (c *pctx) walletID() (int64, error) {
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO premium_wallets(account_id, world_id) VALUES ($1,$2) ON CONFLICT (account_id, world_id) DO NOTHING`,
		c.pl.AccountID, c.pl.WorldID); err != nil {
		return 0, err
	}
	var id int64
	err := c.tx.QueryRow(c.ctx, `SELECT id FROM premium_wallets WHERE account_id=$1 AND world_id=$2`, c.pl.AccountID, c.pl.WorldID).Scan(&id)
	return id, err
}

// ServiceInstance is a purchased service of a player.
type ServiceInstance struct {
	ID        int64      `json:"id"`
	Service   string     `json:"service"`
	Group     string     `json:"group"`
	Level     int        `json:"level"`
	PricePaid int64      `json:"pricePaid"`
	Status    string     `json:"status"`
	StartedAt time.Time  `json:"startedAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

const instCols = `id, service_code, service_group, level, price_paid, status, started_at, expires_at, ended_at`

func scanInst(r pgx.Row) (*ServiceInstance, error) {
	var i ServiceInstance
	err := r.Scan(&i.ID, &i.Service, &i.Group, &i.Level, &i.PricePaid, &i.Status, &i.StartedAt, &i.ExpiresAt, &i.EndedAt)
	return &i, err
}

// ServiceLevelView is one orderable level of the catalog. Unknown values stay absent (never replaced).
type ServiceLevelView struct {
	Level           int   `json:"level"`
	Price           int64 `json:"price,omitempty"`
	DurationSeconds int64 `json:"durationSeconds,omitempty"`
	CooldownMonths  int   `json:"cooldownMonths,omitempty"`
	Orderable       bool  `json:"orderable"`
}

type ServiceView struct {
	ID                  string             `json:"id"`
	Group               string             `json:"group"`
	Renewal             string             `json:"renewal,omitempty"`
	ForbiddenUnderSiege bool               `json:"forbiddenUnderSiege,omitempty"`
	Levels              []ServiceLevelView `json:"levels"`
}

type ServicesView struct {
	Catalog []ServiceView     `json:"catalog"`
	Active  []ServiceInstance `json:"active"`
}

// Services lists the pack catalog and the player's active instances.
func (c *pctx) Services() (*ServicesView, error) {
	v := &ServicesView{Catalog: []ServiceView{}, Active: []ServiceInstance{}}
	for _, s := range c.p.Services {
		sv := ServiceView{ID: s.ID, Group: s.Group, Renewal: s.Renewal, ForbiddenUnderSiege: s.ForbiddenUnderSiege}
		for i, l := range s.Levels {
			lv := ServiceLevelView{Level: i + 1, CooldownMonths: l.CooldownMonths, Orderable: !l.PriceUnknown && !l.DurationUnknown}
			if !l.PriceUnknown {
				lv.Price = l.Price
			}
			if !l.DurationUnknown {
				lv.DurationSeconds = l.DurationSeconds
			}
			sv.Levels = append(sv.Levels, lv)
		}
		v.Catalog = append(v.Catalog, sv)
	}
	rows, err := c.tx.Query(c.ctx, `SELECT `+instCols+` FROM service_instances WHERE player_id=$1 AND status='active' ORDER BY id`, c.pl.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		i, err := scanInst(rows)
		if err != nil {
			return nil, err
		}
		v.Active = append(v.Active, *i)
	}
	return v, rows.Err()
}

// ServiceOrderResult reports what an order did.
type ServiceOrderResult struct {
	Action   string          `json:"action"` // created | extended | upgraded
	Instance ServiceInstance `json:"instance"`
	Balance  int64           `json:"balance"`
}

// OrderService buys one level of a pack service with pearls.
// R-PAY-1 price and duration come from the pack; unknown values are refused.
// R-PAY-2 upgrade_replaces: a weaker level never extends a stronger active one; a stronger one replaces it.
// R-PAY-3 one active instance per player and group. R-PAY-4 expiry is a game event.
// R-PAY-5 cooldown. R-PAY-6 siege. R-PAY-7 attack lockout.
func (c *pctx) OrderService(code string, level int) (*ServiceOrderResult, error) {
	svc := -1
	for i := range c.p.Services {
		if c.p.Services[i].ID == code {
			svc = i
		}
	}
	if svc < 0 {
		return nil, notFound("service")
	}
	s := c.p.Services[svc]
	if level < 1 || level > len(s.Levels) {
		return nil, invalid("level must be 1..%d", len(s.Levels))
	}
	l := s.Levels[level-1]
	if l.PriceUnknown || l.Price < 1 {
		return nil, rule("price_unknown", "the price of %s level %d is not known; it cannot be ordered", code, level)
	}
	if l.DurationUnknown || l.DurationSeconds < 1 {
		return nil, rule("duration_unknown", "the duration of %s level %d is not known; it cannot be ordered", code, level)
	}
	if s.ForbiddenUnderSiege {
		if siege, err := c.openAttackOnMe(nil); err != nil {
			return nil, err
		} else if siege {
			return nil, rule("service_forbidden_under_siege", "%s cannot be ordered while the player is under attack", code)
		}
	}
	if lock := s.Params["attackLockoutSeconds"].Base; lock > 0 {
		until := c.now.Add(time.Duration(lock * float64(time.Second)))
		if busy, err := c.openAttackOnMe(&until); err != nil {
			return nil, err
		} else if busy {
			return nil, rule("attack_lockout", "%s cannot be ordered within %.0f seconds of an attack", code, lock)
		}
	}
	walletID, err := c.walletID()
	if err != nil {
		return nil, err
	}
	// The player row is locked, so the active row below cannot change under us.
	cur, err := scanInst(c.tx.QueryRow(c.ctx, `SELECT `+instCols+` FROM service_instances WHERE player_id=$1 AND service_group=$2 AND status='active' FOR UPDATE`, c.pl.ID, s.Group))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		cur = nil
	}
	if cur != nil && cur.Service != code {
		return nil, conflict("service_group_busy", "service %s of group %s is active; only one service per group", cur.Service, s.Group)
	}
	if cur != nil && s.Renewal == "upgrade_replaces" && level < cur.Level {
		return nil, rule("weaker_level", "level %d cannot replace or extend the active level %d", level, cur.Level)
	}
	if cur == nil {
		if err := c.checkCooldown(code, s.Levels); err != nil {
			return nil, err
		}
	}
	if err := c.requirePremium(walletID, l.Price); err != nil {
		return nil, err
	}
	dur := time.Duration(l.DurationSeconds) * time.Second
	var res ServiceOrderResult
	switch {
	case cur != nil && level == cur.Level:
		res.Action = "extended"
		exp := cur.ExpiresAt.Add(dur)
		if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='service_expire' AND ref_id=$1 AND status='pending'`, cur.ID); err != nil {
			return nil, err
		}
		if _, err := c.tx.Exec(c.ctx, `UPDATE service_instances SET expires_at=$2, price_paid=price_paid+$3 WHERE id=$1`, cur.ID, exp, l.Price); err != nil {
			return nil, err
		}
		cur.ExpiresAt, cur.PricePaid = exp, cur.PricePaid+l.Price
		res.Instance = *cur
	default:
		res.Action = "created"
		if cur != nil { // a stronger level cancels the current one irrevocably, no refund
			res.Action = "upgraded"
			if _, err := c.tx.Exec(c.ctx, `UPDATE game_events SET status='cancelled' WHERE kind='service_expire' AND ref_id=$1 AND status='pending'`, cur.ID); err != nil {
				return nil, err
			}
			if _, err := c.tx.Exec(c.ctx, `UPDATE service_instances SET status='replaced', ended_at=$2 WHERE id=$1`, cur.ID, c.now); err != nil {
				return nil, err
			}
		}
		if _, err := c.tx.Exec(c.ctx, `INSERT INTO service_defs(code, service_group, pack_id) VALUES ($1,$2,$3) ON CONFLICT (code) DO NOTHING`, code, s.Group, c.p.ID); err != nil {
			return nil, err
		}
		exp := c.now.Add(dur)
		in, err := scanInst(c.tx.QueryRow(c.ctx, `INSERT INTO service_instances(player_id, service_code, service_group, level, price_paid, started_at, expires_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING `+instCols, c.pl.ID, code, s.Group, level, l.Price, c.now, exp))
		if err != nil {
			if pgCode(err) == "23503" { // service_defs holds this code under another group
				return nil, conflict("service_group_changed", "service %s is registered under another group", code)
			}
			return nil, err
		}
		res.Instance = *in
	}
	ref := "svc:" + itoa(res.Instance.ID) + "@" + itoa(res.Instance.ExpiresAt.Unix())
	if _, err := c.tx.Exec(c.ctx, `INSERT INTO premium_ledger(wallet_id, delta, reason, ref, service_instance_id) VALUES ($1,$2,'service_spend',$3,$4)`,
		walletID, -l.Price, ref, res.Instance.ID); err != nil {
		return nil, err
	}
	if err := schedule(c.ctx, c.tx, c.pl.WorldID, c.pl.ID, "service_expire", res.Instance.ID, res.Instance.ExpiresAt); err != nil {
		return nil, err
	}
	if err := c.tx.QueryRow(c.ctx, `SELECT balance FROM premium_wallets WHERE id=$1`, walletID).Scan(&res.Balance); err != nil {
		return nil, err
	}
	return &res, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// requirePremium refuses an order the wallet cannot pay (the DB trigger also enforces it).
func (c *pctx) requirePremium(walletID, price int64) error {
	var bal int64
	if err := c.tx.QueryRow(c.ctx, `SELECT balance FROM premium_wallets WHERE id=$1`, walletID).Scan(&bal); err != nil {
		return err
	}
	if bal < price {
		return rule("insufficient_premium", "need %d pearls, have %d", price, bal)
	}
	return nil
}

// checkCooldown (R-PAY-5): after a service ended, the next purchase waits cooldownMonths of the ended level.
func (c *pctx) checkCooldown(code string, levels []pack.ServiceLevel) error {
	var lvl int
	var ended time.Time
	err := c.tx.QueryRow(c.ctx, `SELECT level, ended_at FROM service_instances WHERE player_id=$1 AND service_code=$2 AND status<>'active' ORDER BY ended_at DESC, id DESC LIMIT 1`,
		c.pl.ID, code).Scan(&lvl, &ended)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if lvl < 1 || lvl > len(levels) || levels[lvl-1].CooldownMonths <= 0 {
		return nil
	}
	if next := ended.AddDate(0, levels[lvl-1].CooldownMonths, 0); c.now.Before(next) {
		return rule("service_cooldown", "%s can be ordered again after %s", code, next.UTC().Format(time.RFC3339))
	}
	return nil
}

// openAttackOnMe reports an open attack mission against the player's cities or tiles.
// With `until`, it also counts the player's own outbound attacks and limits to those arriving by `until`.
func (c *pctx) openAttackOnMe(until *time.Time) (bool, error) {
	target := `(EXISTS (SELECT 1 FROM cities ci WHERE ci.deleted_at IS NULL AND ci.player_id=$2 AND ci.x=m.target_x AND ci.y=m.target_y)
		OR EXISTS (SELECT 1 FROM tiles t WHERE t.world_id=m.world_id AND t.x=m.target_x AND t.y=m.target_y AND t.owner_player_id=$2))`
	var found bool
	var err error
	if until == nil {
		err = c.tx.QueryRow(c.ctx, `SELECT EXISTS (SELECT 1 FROM missions m WHERE m.world_id=$1 AND m.kind='attack'
			AND m.status IN ('outbound','stationed') AND m.player_id<>$2 AND `+target+`)`, c.pl.WorldID, c.pl.ID).Scan(&found)
	} else {
		err = c.tx.QueryRow(c.ctx, `SELECT EXISTS (SELECT 1 FROM missions m WHERE m.world_id=$1 AND m.kind='attack'
			AND m.status IN ('outbound','stationed') AND m.arrive_at <= $3 AND (m.player_id=$2 OR `+target+`))`, c.pl.WorldID, c.pl.ID, *until).Scan(&found)
	}
	return found, err
}

// expireService closes an instance whose time ended (R-PAY-4). Idempotent: a closed
// or extended instance is left unchanged.
func (c *pctx) expireService(id int64) error {
	_, err := c.tx.Exec(c.ctx, `UPDATE service_instances SET status='expired', ended_at=expires_at WHERE id=$1 AND status='active' AND expires_at <= $2`, id, c.now)
	return err
}
