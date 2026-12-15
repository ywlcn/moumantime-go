package progression

import (
	"errors"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSeaBot(reg *message.Registry) {
	reg.Register("seaTrade", "getBotFightTeamInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
			return bad("sea actor required")
		}
		obj, err := egyptRequest(q, "uuid")
		if err != nil {
			return bad("invalid NPC query")
		}
		uuid, ok := obj["uuid"].(string)
		if !ok || !gameplay.IsSeaBotUUID(uuid) || len(uuid) > 100 {
			return bad("invalid NPC voyage")
		}
		return m.seaBotRequest(s, q, gameconfig.Row{"uuid": uuid}, false)
	})
}
func (m *Module) seaBotBattle(s *message.Session, q proto.Request, args gameconfig.Row) (message.Result, error) {
	return m.seaBotRequest(s, q, args, true)
}
func (m *Module) seaBotRequest(s *message.Session, q proto.Request, args gameconfig.Row, fight bool) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("sea actor required")
	}
	current, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(current, 1061)
	world := fmt.Sprintf("\x00system/sea/%d", server)
	nonce := ""
	if fight {
		var stale bool
		nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return bad("expired sea request")
		}
	}
	inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000005, Account: world, Attributes: map[string]any{}}
	}}
	readonly := errors.New("sea NPC query read only")
	var out any
	roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
			return gameplay.Deny("sea owner mismatch")
		}
		var er error
		if !fight {
			out, er = m.Context.Engine.SeaBotInfo(rs[world], r, args["uuid"].(string))
			if er != nil {
				return er
			}
			return readonly
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		before := map[string]any{}
		for k, v := range r.Attributes {
			before[k] = v
		}
		out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "seaTrade.fight", args, func(c *storage.Role) (any, error) { return m.Context.Engine.SeaBotFight(rs[world], c, args) })
		if er != nil {
			return er
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		return m.Context.Engine.ObserveActivities(r, before)
	})
	if errors.Is(err, readonly) {
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	}
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	dt, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
}
