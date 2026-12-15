package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandBatch(reg *message.Registry, world string) {
	reg.Register("wonderland", "exploreBatch", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland choice request")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "position", "autoFlag")
		if err != nil {
			return bad()
		}
		activity, ok := message.Integer(obj["activityId"])
		if !ok || activity != 819 || obj["autoFlag"] != true {
			return bad()
		}
		raw, ok := obj["position"].([]any)
		if !ok || len(raw) != 9 {
			return bad()
		}
		positions := []gameplay.WonderlandPosition{}
		for _, v := range raw {
			p, er := message.Object(v)
			if er != nil || len(p) != 2 {
				return bad()
			}
			x, a := message.Integer(p["x"])
			y, b := message.Integer(p["y"])
			if !a || !b {
				return bad()
			}
			positions = append(positions, gameplay.WonderlandPosition{X: x, Y: y})
		}
		nonce, stale, er := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if er != nil {
			return message.Result{}, er
		}
		if stale {
			return message.Result{Response: proto.Refuse(q.Sequence, "expired batch request")}, nil
		}
		var out, push any
		var recipients map[string]int64
		rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			var er error
			out, er = m.Context.Engine.LimitedReceipt(rs[s.Account], nonce, q.Sequence, "wonderland.exploreBatch", obj, func(actor *storage.Role) (any, error) {
				var reply any
				var failure error
				reply, recipients, push, failure = m.Context.Engine.WonderlandBatch(rs[world], actor, activity, positions)
				return reply, failure
			})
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
		m.Context.MarkChanged(s.Account)
		for account := range recipients {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 28869, Data: push})
		}
		detail, err := m.Context.Engine.WonderlandDetail(rs[s.Account])
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}}}}, nil
	})
}
