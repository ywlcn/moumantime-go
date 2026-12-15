package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleRoster(reg *message.Registry, world string) {
	for _, op := range []string{"getRoster", "worship"} {
		op := op
		reg.Register("skyBattle", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "getRoster" {
				keys = append(keys, "rosterId")
			}
			obj, err := egyptRequest(q, keys...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky roster request")}, nil
			}
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok || activity != 805 {
				return bad()
			}
			id := int64(0)
			if op == "getRoster" {
				id, ok = message.Integer(obj["rosterId"])
				if !ok || id < 0 {
					return bad()
				}
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("sky roster role mismatch")
				}
				var er error
				if op == "getRoster" {
					out, er = m.Context.Engine.SkyBattleRoster(rs[world], rs[s.Account], activity, id)
				} else {
					out, er = m.Context.Engine.SkyBattleWorship(rs[world], rs[s.Account], activity)
				}
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
