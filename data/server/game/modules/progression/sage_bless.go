package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const sageBlessWorldAccount = "\x00system/sage-bless"

func (m *Module) registerSageBless(reg *message.Registry) {
	m.registerSageBlessWorld(reg, sageBlessWorldAccount)
}
func (m *Module) registerSageBlessWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getBlessData", "sendBless", "gainBless", "likeBless", "getLikeCount", "settleBless"} {
		reg.Register("sageBless", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sage blessing arguments")}, nil
			}
			obj, err := message.Object(q.Data)
			if q.Data == nil {
				obj = map[string]any{}
				err = nil
			}
			if err != nil {
				return bad()
			}
			var id int64
			var skip bool
			var desc string
			switch op {
			case "getBlessData", "settleBless":
				if len(obj) != 0 {
					return bad()
				}
			case "sendBless":
				if len(obj) != 1 {
					return bad()
				}
				var ok bool
				desc, ok = obj["desc"].(string)
				if !ok {
					return bad()
				}
			default:
				n, ok := message.Integer(obj["blessId"])
				if !ok || n < 1 || n > 9007199254740991 {
					return bad()
				}
				id = n
				if op == "gainBless" {
					if len(obj) != 2 {
						return bad()
					}
					skip, ok = obj["isSkip"].(bool)
					if !ok {
						return bad()
					}
				} else if len(obj) != 1 {
					return bad()
				}
			}
			var actual []*storage.Role
			var recipientServer int64
			if op == "sendBless" {
				actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if er != nil {
					return message.Result{}, er
				}
				recipientServer = gameplay.Get(actor, 1061)
				actual, err = m.Context.Store.ServerRoleIdentities(recipientServer)
				if err != nil {
					return message.Result{}, err
				}
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000941, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("sage blessing owner mismatch")
				}
				if op == "sendBless" && gameplay.Get(r, 1061) != recipientServer {
					return gameplay.Deny("blessing server changed; retry")
				}
				var er error
				out, er = m.Context.Engine.SageBless(rs[world], r, op, id, skip, desc)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: out}
			if op != "getBlessData" && op != "getLikeCount" {
				dt, er := rs[s.Account].Snapshot()
				if er != nil {
					return message.Result{}, er
				}
				response.Changed = dt
				m.Context.MarkChanged(s.Account)
			}
			if op == "sendBless" {
				for _, r := range actual {
					if gameplay.Get(r, 1061) == gameplay.Get(rs[s.Account], 1061) && r.Account != "" {
						m.Context.Enqueue(r.Account, proto.Push{Sequence: -3, OpCode: 94181, Data: out})
					}
				}
			}
			return message.Result{Response: response}, nil
		})
	}
}
