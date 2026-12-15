package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireEconomy(reg *message.Registry) {
	m.registerYanFireEconomyWorld(reg, unionAccount)
}
func (m *Module) registerYanFireEconomyWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getRedPoint", "getTaskStrategicReward", "reputationInfo", "receiveReputationReward"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire economy arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			var id int64
			var tiles []int64
			var ok bool
			if op == "reputationInfo" || op == "receiveReputationReward" {
				id, ok = integer(q.Data)
				if !ok {
					return bad()
				}
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				n := 1
				if op == "getTaskStrategicReward" {
					n = 2
					values, valid := obj["tileList"].([]any)
					if !valid || len(values) == 0 || len(values) > 200 {
						return bad()
					}
					for _, v := range values {
						tile, valid := integer(v)
						if !valid {
							return bad()
						}
						tiles = append(tiles, tile)
					}
				}
				if len(obj) != n {
					return bad()
				}

				id, ok = integer(obj["activityId"])
				if !ok {
					return bad()
				}
			}
			if id != gameplay.YanFireActivityID {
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
				data, err = m.Context.Engine.YanFireEconomyCommand(roles[world], actor, op, id, tiles)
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
