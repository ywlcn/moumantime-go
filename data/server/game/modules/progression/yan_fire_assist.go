package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireAssist(reg *message.Registry) {
	m.registerYanFireAssistWorld(reg, unionAccount)
}
func (m *Module) registerYanFireAssistWorld(reg *message.Registry, world string) {
	for _, op := range []string{"assist"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire officer arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok {
				return bad()
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			tile, ok := integer(obj["tileTid"])
			if !ok {
				return bad()
			}
			saved, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			wire := fmt.Sprintf("3-813,%d", gameplay.Get(saved, 16195))
			scope, err := m.Context.Engine.YanFireChatScope(saved, wire)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			var data any
			var before gameplay.YanFireBattleVersion
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{scope: func() *storage.Role { return gameplay.ChatInitial(scope) }, world: func() *storage.Role {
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
				data, err = m.Context.Engine.YanFireAssist(roles[world], actor, roles[scope], id, tile)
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
