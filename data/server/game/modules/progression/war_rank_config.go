package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarRankConfig(reg *message.Registry) {
	reg.Register("war", "getRankCfg", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return bad("war actor required")
		}
		obj, err := egyptRequest(q, "tier")
		if err != nil {
			return bad("invalid rank config fields")
		}
		tier, ok := message.Integer(obj["tier"])
		if !ok {
			return bad("invalid war tier")
		}
		r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if r.ID != s.RoleID {
			return bad("war actor changed")
		}
		out, err := m.Context.Engine.WarRankConfig(r, tier)
		if err != nil {
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
