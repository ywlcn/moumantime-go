package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"time"
)

type WarOrder struct {
	Union, Round, From, To, Operator, Start, Fight, End int64
	Pending, Cancelled, Expired                         bool
}
type warOrderQuota struct{ Round, Anchor, Left int64 }
type warOrders struct {
	Orders map[string]*WarOrder
	Quotas map[int64]*warOrderQuota
}

type WarOrderPush struct {
	World string
	Round int64
}

type WarOrderTeamPush struct{ Account string }

func (p *WarOrderTeamPush) SharedAccount() string { return p.Account }
func (p *WarOrderTeamPush) Refresh(r *storage.Role) (int, any, error) {
	v, err := WarMovementSnapshot(r)
	if err != nil {
		return 0, nil, err
	}
	a, err := WarAssaultTeams(r)
	if err != nil {
		return 0, nil, err
	}
	return 80090101, append(v, a...), nil
}

func (p *WarOrderPush) SharedAccount() string { return p.World }
func (p *WarOrderPush) Refresh(r *storage.Role) (int, any, error) {
	if _, err := readWarOrders(r); err != nil {
		return 0, nil, err
	}
	return 80090106, WarOrderViews(r, p.Round), nil
}

func warOrderKey(g, city int64) string { return fmt.Sprintf("%d:%d", g, city) }
func (e *Engine) warOrderRest(at int64) bool {
	d := int64(time.Unix(at, 0).In(time.FixedZone("war", 28800)).Weekday())
	if d == 0 {
		d = 7
	}
	for _, n := range e.Config.Constants.A("WAR_DAY_REST") {
		if gameconfig.Number(n) == d {
			return true
		}
	}
	return false
}
func (e *Engine) warOrderLimit(r *storage.Role) int64 {
	day := (e.Sec()-Get(r, 36041))/86400 + 1
	chosen := int64(0)
	limit := int64(0)
	for _, v := range e.Config.Tables["WarProcess"] {
		if v.N("map") != Get(r, 71041) || len(v.A("end_day")) == 0 {
			continue
		}
		end := gameconfig.Number(v.A("end_day")[0])
		if end >= day && (chosen == 0 || end < chosen) {
			chosen = end
			limit = v.N("declare_limit")
		}
	}
	return limit
}
func (e *Engine) warOrderTime() (int64, int64, int64, bool, error) {
	d, f := e.Config.Constants.A("WAR_DECLARE_TIME"), e.Config.Constants.A("WAR_FIGHT_TIME")
	if len(d) != 2 || len(f) != 2 {
		return 0, 0, 0, false, Deny("war schedule missing")
	}
	now := e.Sec()
	zero := (now+28800)/86400*86400 - 28800
	sec := now - zero
	pending := sec < gameconfig.Number(d[0]) || sec >= gameconfig.Number(f[1]) || e.warOrderRest(now)
	if !pending && (sec > gameconfig.Number(d[1])) {
		return 0, 0, 0, false, Deny("declaration window closed")
	}
	if sec >= gameconfig.Number(f[1]) {
		zero += 86400
	}
	for i := 0; i < 8 && e.warOrderRest(zero); i++ {
		zero += 86400
	}
	start := now
	if pending {
		start = zero + gameconfig.Number(d[0])
	}
	return start, zero + gameconfig.Number(f[0]), zero + gameconfig.Number(f[1]), pending, nil
}
func readWarOrders(shared *storage.Role) (warOrders, error) {
	s, err := readPrivate[warOrders](shared, "war:orders:v1")
	if s.Orders == nil {
		s.Orders = map[string]*WarOrder{}
	}
	if s.Quotas == nil {
		s.Quotas = map[int64]*warOrderQuota{}
	}
	return s, err
}
func (e *Engine) WarOrdersSync(shared *storage.Role, roles map[string]*storage.Role) error {
	s, err := readWarOrders(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	for _, o := range s.Orders {
		g := u.Guilds[o.Union]
		if g == nil {
			o.Cancelled = true
			continue
		}
		m, ok := g.Members[g.Leader]
		r := roles[m.Account]
		if !ok || r == nil {
			return ErrUnionParticipants
		}
		if o.Round != Get(r, 63041) || Get(r, 16042) != 12 {
			o.Cancelled = true
			continue
		}
		o.Expired = e.Sec() > o.End
		if o.Pending && e.Sec() >= o.Start {
			source := world.Cities[o.From]
			if o.From != o.To && (source == nil || source.Round != o.Round || source.Owner != o.Union) {
				o.Cancelled = true
				continue
			}
			o.Pending = false
		}
	}
	for acc, r := range roles {
		if acc == shared.Account {
			continue
		}
		for key := range r.Attributes {
			n, er := strconv.ParseInt(key, 10, 64)
			if er == nil && (n%100000 == 31041 || n%100000 == 32041) {
				r.Set(n, 0)
			}
		}
		g := u.ForRole(r.ID)
		if g == nil {
			continue
		}
		q := s.Quotas[g.ID]
		limit := e.warOrderLimit(r)
		if q == nil || q.Round != Get(r, 63041) {
			q = &warOrderQuota{Round: Get(r, 63041), Anchor: e.Sec(), Left: limit}
			s.Quotas[g.ID] = q
		} else if e.Sec()-q.Anchor >= 172800 {
			q.Anchor += (e.Sec() - q.Anchor) / 172800 * 172800
			q.Left = limit
		}
		r.Set(16041, q.Left)
		r.Set(17041, q.Anchor)
		for _, o := range s.Orders {
			if o.Union == g.ID && o.Round == Get(r, 63041) && o.Pending && !o.Cancelled {
				r.Set(Key(31041, o.To), o.From)
				r.Set(Key(32041, o.To), o.Operator)
			}
		}
	}
	return writePrivate(shared, "war:orders:v1", s)
}
func WarOrderViews(shared *storage.Role, round int64) []any {
	s, err := readWarOrders(shared)
	if err != nil {
		return []any{}
	}
	out := []any{}
	keys := []string{}
	for k := range s.Orders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		o := s.Orders[k]
		if o.Round != round || o.Pending {
			continue
		}
		start := o.Start
		if o.Cancelled || o.Expired {
			start = 0
		}
		out = append(out, map[string]any{"unionId": o.Union, "from": o.From, "to": o.To, "startTime": start})
	}
	return out
}
func (e *Engine) warDeclared(shared, r *storage.Role, city int64) (*WarOrder, bool) {
	s, err := readWarOrders(shared)
	if err != nil {
		return nil, false
	}
	o := s.Orders[warOrderKey(Get(r, 1052), city)]
	return o, o != nil && !o.Pending && !o.Cancelled && o.Round == Get(r, 63041) && e.Sec() <= o.End
}
func (e *Engine) WarOrderCommand(shared, r *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || Get(r, 16042) != 12 {
		return nil, Deny("war inactive")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	if op == "autoFight" || op == "autoDefend" {
		kind := args.N("soldierType")
		if _, err = e.WarSoldierProjection(r, kind, Get(r, Key(90041, kind))); err != nil {
			return nil, err
		}
		enabled, ok := args[op].(bool)
		if !ok {
			return nil, Deny("invalid auto setting")
		}
		if enabled && Get(r, 48041) > e.Sec() {
			return nil, Deny("war rejoin cooldown")
		}
		key := int64(20041)
		if op == "autoDefend" {
			key = 33041
		}
		r.Set(Key(key, kind), enabled)
		return true, nil
	}
	if g.WarCommand == nil || !g.WarCommand.Commanders[r.ID] {
		return nil, Deny("commander required")
	}
	if err = e.WarOrdersSync(shared, roles); err != nil {
		return nil, err
	}
	s, err := readWarOrders(shared)
	if err != nil {
		return nil, err
	}
	city := args.N("cityTid")
	if op == "declare" {
		city = args.N("targetCity")
	}
	key := warOrderKey(g.ID, city)
	old := s.Orders[key]
	if op == "cancelPreDeclare" {
		if old == nil || old.Cancelled || !old.Pending || old.Round != Get(r, 63041) {
			return nil, Deny("pending declaration missing")
		}
		old.Cancelled = true
		old.Pending = false
		s.Quotas[g.ID].Left = min(e.warOrderLimit(r), s.Quotas[g.ID].Left+1)
	} else if op == "declare" {
		if old != nil && !old.Cancelled && old.Round == Get(r, 63041) && old.End >= e.Sec() {
			return nil, Deny("declaration already exists")
		}
		from := args.N("startCity")
		source, target := e.Config.Get("WarCity", from), e.Config.Get("WarCity", city)
		if source == nil || target == nil || source.N("map") != Get(r, 71041) || target.N("map") != Get(r, 71041) {
			return nil, Deny("current map city required")
		}
		world, er := readWarTerritory(shared)
		if er != nil {
			return nil, er
		}
		owned := world.Cities[from]
		if from == city {
			if city != Get(r, 25041) {
				return nil, Deny("landing capital mismatch")
			}
			for _, c := range world.Cities {
				if c.Round == Get(r, 63041) && c.Owner == g.ID {
					return nil, Deny("guild already landed")
				}
			}
		} else {
			if owned == nil || owned.Round != Get(r, 63041) || owned.Owner != g.ID {
				return nil, Deny("declaration source unowned")
			}
			near := false
			for _, id := range target.A("near") {
				near = near || gameconfig.Number(id) == from
			}
			if !near {
				return nil, Deny("declaration target not adjacent")
			}
		}
		if c := world.Cities[city]; c != nil && c.Round == Get(r, 63041) && c.Owner == g.ID {
			return nil, Deny("target already held")
		}
		if err = e.warCityOpeningCheck(r, city); err != nil {
			return nil, err
		}
		if err = e.warCenterBattleDayCheck(r, city); err != nil {
			return nil, err
		}
		start, fight, end, pending, er := e.warOrderTime()
		if er != nil {
			return nil, er
		}
		if end >= Get(r, 39041) {
			return nil, Deny("declaration extends beyond round")
		}
		n := int64(0)
		for _, o := range s.Orders {
			if o.To == city && o.Round == Get(r, 63041) && !o.Cancelled && o.End >= e.Sec() {
				n++
			}
		}
		if n >= e.Config.Constants.N("WAR_DECLARE_UNION_LIMIT") {
			return nil, Deny("target declaration capacity reached")
		}
		q := s.Quotas[g.ID]
		if q == nil || q.Left <= 0 {
			return nil, Deny("declaration horns exhausted")
		}
		q.Left--
		s.Orders[key] = &WarOrder{Union: g.ID, Round: Get(r, 63041), From: from, To: city, Operator: r.ID, Start: start, Fight: max(fight, start+e.Config.Constants.N("WAR_CAR_TIME")), End: end, Pending: pending}
	} else {
		return nil, Deny("unknown war order")
	}
	if err = writePrivate(shared, "war:orders:v1", s); err != nil {
		return nil, err
	}
	return true, e.WarOrdersSync(shared, roles)
}
