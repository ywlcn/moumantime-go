package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireAutomatic(reg *message.Registry) {
	m.registerYanFireAutomaticWorld(reg, unionAccount)
}
func (m *Module) registerYanFireAutomaticWorld(reg *message.Registry, world string) {
	for _, op := range []string{"setAutoMove", "setAutoSummon", "setStrategicObj"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire automatic arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 3 {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok {
				return bad()
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			kind, ok := integer(obj["soldierType"])
			if !ok || kind > 4 {
				return bad()
			}
			target := int64(0)
			enabled := false
			if op == "setStrategicObj" {
				target, ok = integer(obj["tileTid"])
				if !ok {
					return bad()
				}
			} else {
				enabled, ok = obj["auto"].(bool)
				if !ok {
					return bad()
				}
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
				data, err = m.Context.Engine.YanFireAutomaticCommand(roles[world], actor, op, id, kind, target, enabled)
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
