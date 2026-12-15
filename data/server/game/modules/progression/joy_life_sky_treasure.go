package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeSkyTreasure(reg *message.Registry) {
	reg.Register("lottery", "selectType", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		id, validID := message.Integer(obj["activityId"])
		typ, validType := message.Integer(obj["type"])
		if err != nil || len(obj) != 2 || !validID || !validType {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid lottery selection")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			return m.Context.Engine.LotterySelectType(r, id, typ)
		})
	})
	reg.Register("lottery", "getDataValue", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		id, valid := message.Integer(obj["activityId"])
		if err != nil || len(obj) != 1 || !valid || id != 817 {
			return message.Result{Response: proto.Refuse(q.Sequence, "unsupported treasure data")}, nil
		}
		r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if r.ID != s.RoleID {
			return message.Result{Response: proto.Refuse(q.Sequence, "treasure role mismatch")}, nil
		}
		out, err := m.Context.Engine.JoyLifeSkyLotteryData(r)
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
	reg.Register("lottery", "draw", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		id, ok := message.Integer(obj["activityId"])
		n, valid := message.Integer(obj["drawCount"])
		if err != nil || len(obj) != 2 || !ok || !valid || id != 817 || n != 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "unsupported treasure draw")}, nil
		}
		r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		scope, err := m.Context.Engine.JoyLifeSkyTreasureScope(r)
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		var out any
		roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}, func(rs map[string]*storage.Role) error {
			actor := rs[s.Account]
			if actor.ID != s.RoleID {
				return gameplay.Deny("treasure role mismatch")
			}
			var er error
			out, er = m.Context.Engine.JoyLifeSkyTreasureDraw(rs[scope], actor)
			if er != nil {
				return er
			}
			return m.Context.Engine.Sync(actor)
		})
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		changed, err := roles[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	})
}
