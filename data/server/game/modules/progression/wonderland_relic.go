package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandRelic(reg *message.Registry, world string) {
	reg.Register("wonderland", "doEventRelic", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland choice request")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "islandId", "position", "index", "autoFlag")
		if err != nil {
			return bad()
		}
		activity, ok := message.Integer(obj["activityId"])
		if !ok || activity != 819 || (obj["autoFlag"] != false && obj["autoFlag"] != true) {
			return bad()
		}
		island, ok := message.Integer(obj["islandId"])
		if !ok {
			return bad()
		}
		index, ok := message.Integer(obj["index"])
		if !ok {
			return bad()
		}
		p, err := message.Object(obj["position"])
		if err != nil || len(p) != 2 {
			return bad()
		}
		x, ok := message.Integer(p["x"])
		if !ok {
			return bad()
		}
		y, ok := message.Integer(p["y"])
		if !ok {
			return bad()
		}
		nonce, stale, er := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if er != nil {
			return message.Result{}, er
		}
		if stale {
			return message.Result{Response: proto.Refuse(q.Sequence, "expired relic request")}, nil
		}
		var out, push any
		var recipients map[string]int64
		rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			if obj["autoFlag"] == true {
				if er := m.Context.Engine.WonderlandHelperAllowed(rs[s.Account]); er != nil {
					return er
				}
			}
			var er error
			out, er = m.Context.Engine.LimitedReceipt(rs[s.Account], nonce, q.Sequence, "wonderland.doEventRelic", obj, func(actor *storage.Role) (any, error) {
				var reply any
				var failure error
				reply, recipients, push, failure = m.Context.Engine.WonderlandRelic(rs[world], actor, activity, island, index, gameplay.WonderlandPosition{X: x, Y: y})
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
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	})
}
