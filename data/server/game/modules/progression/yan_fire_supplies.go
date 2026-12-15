package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireSupplies(reg *message.Registry) {
	m.registerYanFireSuppliesWorld(reg, unionAccount)
}
func (m *Module) registerYanFireSuppliesWorld(reg *message.Registry, world string) {
	for _, op := range []string{"useCavalryItem", "autoUseItem", "backAutoUseItem", "getUseItemRecord"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire supplies arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok {
				return bad()
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			count := int64(0)
			enabled := false
			fields := 1
			switch op {
			case "useCavalryItem":
				fields = 2
				count, ok = integer(obj["useCount"])
				if !ok || count > 100000 {
					return bad()
				}
			case "autoUseItem":
				fields = 3
				count, ok = message.Integer(obj["count"])
				if !ok || count < 0 || count > 100000 {
					return bad()
				}
				enabled, ok = obj["autoUseItem"].(bool)
				if !ok {
					return bad()
				}
			}
			if len(obj) != fields {
				return bad()
			}
			var data any
			var before gameplay.YanFireBattleVersion
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				before, err = gameplay.YanFireBattleRevision(roles[world])
				if err != nil {
					return err
				}
				data, err = m.Context.Engine.YanFireSuppliesCommand(roles[world], actor, op, id, count, enabled)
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
			pushes, err := m.yanFireCurrentPushes(roles[world], s, before)
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
