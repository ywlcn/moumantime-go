package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireBase(reg *message.Registry) {
	m.registerYanFireBaseWorld(reg, unionAccount)
}
func (m *Module) registerYanFireBaseWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getPlayerData", "enterChoose", "selectChoose", "syncPlayerDt"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire arguments")}, nil
			}
			var id, camp int64
			var ok bool
			if op == "getPlayerData" || op == "syncPlayerDt" {
				id, ok = message.Integer(q.Data)
				if !ok {
					return bad()
				}
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				n := 1
				if op == "selectChoose" {
					n = 2
					camp, ok = message.Integer(obj["campId"])
					if !ok || camp < 1 || camp > 3 {
						return bad()
					}
				}
				if len(obj) != n {
					return bad()
				}
				id, ok = message.Integer(obj["activityId"])
				if !ok {
					return bad()
				}
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
				world: func() *storage.Role {
					return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
				},
				s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
			}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				data, err = m.Context.Engine.YanFireBase(roles[world], actor, op, id, camp)
				if err != nil {
					return err
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
