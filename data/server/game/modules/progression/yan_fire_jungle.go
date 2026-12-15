package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireJungle(reg *message.Registry) {
	m.registerYanFireJungleWorld(reg, unionAccount)
}
func (m *Module) registerYanFireJungleWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getJungleRank", "getJungleRecord", "settleJungleReward"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire officer arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			obj, err := message.Object(q.Data)
			if err != nil || (op != "settleJungleReward" && len(obj) != 1 || op == "settleJungleReward" && len(obj) != 2) {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok {
				return bad()
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			index := int64(0)
			if op == "settleJungleReward" {
				index, ok = integer(obj["index"])
				if !ok || index > 5 {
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
				data, err = m.Context.Engine.YanFireJungleCommand(roles[world], actor, op, id, index)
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
