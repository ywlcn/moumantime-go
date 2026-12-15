package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandLight(reg *message.Registry, world string) {
	reg.Register("wonderland", "doEventLight", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland light request")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "islandId", "position", "lightPositions", "autoFlag")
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
		raw, ok := obj["lightPositions"].([]any)
		if !ok || len(raw) != 5 {
			return bad()
		}
		positions := make([]gameplay.WonderlandPosition, 0, 5)
		for _, value := range raw {
			v, er := message.Object(value)
			if er != nil || len(v) != 2 {
				return bad()
			}
			x, a := message.Integer(v["x"])
			y, b := message.Integer(v["y"])
			if !a || !b {
				return bad()
			}
			positions = append(positions, gameplay.WonderlandPosition{X: x, Y: y})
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
		var out *gameplay.WonderlandChoiceResult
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
			out, er = m.Context.Engine.WonderlandLight(rs[world], rs[s.Account], activity, island, gameplay.WonderlandPosition{X: x, Y: y}, positions)
			if er == nil {
				recipients, er = gameplay.WonderlandGuardianRecipients(rs[world], rs[s.Account])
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
		m.Context.MarkChanged(s.Account)
		for account := range recipients {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 28869, Data: out.Push})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out.Response, Changed: changed}}, nil
	})
}
