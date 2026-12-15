package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandHelpReceive(reg *message.Registry, world string) {
	for _, op := range []string{"helpLogReceive", "helpLogReceiveAll"} {
		reg.Register("wonderland", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				response := proto.Refuse(q.Sequence, reason)
				return message.Result{Response: response}, nil
			}
			bad := func() (message.Result, error) {
				return refuse("invalid wonderland reward request")
			}
			keys := []string{"activityId"}
			all := op == "helpLogReceiveAll"
			if !all {
				keys = append(keys, "islandId", "position")
			}
			obj, err := egyptRequest(q, keys...)
			if err != nil {
				return bad()
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != 819 {
				return bad()
			}
			island := int64(0)
			pos := gameplay.WonderlandPosition{}
			if !all {
				island, ok = message.Integer(obj["islandId"])
				if !ok || island < 1 || island > 3 {
					return bad()
				}
				p, er := message.Object(obj["position"])
				if er != nil || len(p) != 2 {
					return bad()
				}
				pos.X, ok = message.Integer(p["x"])
				if !ok || pos.X < 0 || pos.X > 256 {
					return bad()
				}
				pos.Y, ok = message.Integer(p["y"])
				if !ok || pos.Y < 0 || pos.Y > 256 {
					return bad()
				}
			}
			var out any
			var realtime map[string][]*gameplay.WonderlandRealtimePush
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("wonderland role mismatch")
				}
				var er error
				out, er = m.Context.Engine.WonderlandHelpReceive(rs[world], rs[s.Account], id, island, pos, all)
				if er == nil {
					realtime, er = m.Context.Engine.WonderlandRealtime(rs[world], rs[s.Account], op)
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return refuse(err.Error())
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			m.enqueueWonderlandRealtime(realtime)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}
