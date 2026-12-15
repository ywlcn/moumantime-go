package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleOrder(reg *message.Registry, world string) {
	reg.Register("skyBattle", "setBattleOrder", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky battle order request")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "orderType", "playerOrder")
		if err != nil {
			return bad()
		}
		activity, ok := message.Integer(obj["activityId"])
		if !ok {
			return bad()
		}
		typ, ok := message.Integer(obj["orderType"])
		if !ok {
			return bad()
		}
		raw, ok := obj["playerOrder"].([]any)
		if !ok || len(raw) != 3 {
			return bad()
		}
		order := make([]int64, 3)
		for i, v := range raw {
			n, ok := message.Integer(v)
			if !ok || n < 0 || n > 9007199254740991 {
				return bad()
			}
			order[i] = n
		}
		var out any
		var change *gameplay.SkyBattleTeamChange
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("sky battle role mismatch")
			}
			var er error
			out, change, er = m.Context.Engine.SkyBattleSetOrder(rs[world], rs[s.Account], activity, typ, order)
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		for id, account := range change.Accounts {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760124, Data: &gameplay.SkyBattleTeamPush{Engine: m.Context.Engine, World: world, Recipient: id, Change: *change}})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
