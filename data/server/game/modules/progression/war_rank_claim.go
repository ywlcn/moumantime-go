package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarRankClaims(reg *message.Registry, world string) {
	for _, op := range []string{"getRankAward", "gainCenterReward"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.warRankRequest(s, q, op, world)
		})
	}
}
func (m *Module) warRankRequest(s *message.Session, q proto.Request, op, world string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("war rank actor required")
	}
	fields := []string{}
	if op == "getRankAward" {
		fields = []string{"rankTid"}
	}
	if op == "rank" {
		fields = []string{"tid", "count", "local"}
	}
	obj, err := egyptRequest(q, fields...)
	if err != nil {
		return bad("invalid war rank request")
	}
	tid, count := int64(0), int64(0)
	if op == "getRankAward" {
		n, ok := message.Integer(obj["rankTid"])
		if !ok {
			return bad("invalid rank ID")
		}
		tid = n
	}
	if op == "rank" {
		n, ok := message.Integer(obj["tid"])
		c, yes := message.Integer(obj["count"])
		local, valid := obj["local"].(bool)
		if !ok || !yes || !valid || !local {
			return bad("invalid rank scope")
		}
		tid, count = n, c
	}
	initial := func() *storage.Role {
		return &storage.Role{Account: world, ID: 9000000000003, Attributes: map[string]any{}}
	}
	shared, err := m.Context.Store.LoadOrCreate(world, initial)
	if err != nil {
		return message.Result{}, err
	}
	accounts, err := gameplay.WarIntelParticipants(shared)
	if err != nil {
		return message.Result{}, err
	}
	inits := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	for _, a := range accounts {
		inits[a] = func() *storage.Role { return m.Context.Initialize(a) }
	}
	nonce := ""
	if op != "rank" {
		var stale bool
		nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return bad("expired war rank request")
		}
	}
	var out any
	roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		actor := rs[s.Account]
		if actor.ID != s.RoleID {
			return gameplay.Deny("war rank owner mismatch")
		}
		need, er := gameplay.WarIntelParticipants(rs[world])
		if er != nil {
			return er
		}
		for _, a := range need {
			if rs[a] == nil {
				return gameplay.ErrUnionParticipants
			}
		}
		if er = m.Context.Engine.WarWorldClockSync(rs[world], rs); er != nil {
			return er
		}
		for a, r := range rs {
			if a != world {
				if er = m.Context.Engine.WarFoundationSync(r); er != nil {
					return er
				}
			}
		}
		if er = m.Context.Engine.WarRankSettlementSync(rs[world], rs); er != nil {
			return er
		}
		if op == "rank" {
			out, er = m.Context.Engine.WarRankView(rs[world], actor, tid, count)
		} else {
			out, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "war."+op, gameconfig.Row{"rankTid": tid}, func(clone *storage.Role) (any, error) {
				return m.Context.Engine.WarRankClaim(rs[world], clone, rs, tid)
			})
		}
		return er
	})
	if err != nil {
		if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
			return bad(err.Error())
		}
		return message.Result{}, err
	}
	dt, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	for a := range roles {
		if a != world {
			m.Context.MarkChanged(a)
		}
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
}
