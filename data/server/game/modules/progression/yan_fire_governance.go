package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireGovernance(reg *message.Registry) {
	m.registerYanFireGovernanceWorld(reg, unionAccount)
}
func (m *Module) registerYanFireGovernanceWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getAllCampPlayerInfo", "getCampUnionList", "setCommander", "setCityMaster", "signTile"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire governance arguments")}, nil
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
			var camp, player, tile int64
			var commanders []int64
			text := ""
			fields := 2
			switch op {
			case "getAllCampPlayerInfo", "getCampUnionList":
				camp, ok = integer(obj["campId"])
				if !ok || camp > 3 {
					return bad()
				}
			case "setCommander":
				values, valid := obj["commanderList"].([]any)
				if !valid || len(values) > 3 {
					return bad()
				}
				for _, v := range values {
					id, valid := integer(v)
					if !valid {
						return bad()
					}
					commanders = append(commanders, id)
				}
			case "setCityMaster":
				fields = 3
				player, ok = integer(obj["playerId"])
				if !ok {
					return bad()
				}
				tile, ok = integer(obj["tileTid"])
				if !ok {
					return bad()
				}
			case "signTile":
				fields = 3
				tile, ok = integer(obj["tileTid"])
				if !ok {
					return bad()
				}
				text, ok = obj["text"].(string)
				if !ok {
					return bad()
				}
			}
			if len(obj) != fields {
				return bad()
			}

			if id != gameplay.YanFireActivityID {
				return bad()
			}
			var data any
			var before gameplay.YanFireBattleVersion
			shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			})
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.YanFireGovernanceAccounts(shared, s.RoleID)
			if err != nil {
				return message.Result{}, err
			}
			initial := map[string]func() *storage.Role{world: func() *storage.Role { return shared }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, account := range accounts {
				key := account
				initial[key] = func() *storage.Role { return m.Context.Initialize(key) }
			}
			roles, err := m.Context.Store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				before, err = gameplay.YanFireBattleRevision(roles[world])
				if err != nil {
					return err
				}
				data, err = m.Context.Engine.YanFireGovernanceCommand(roles[world], actor, op, id, camp, player, tile, commanders, text)
				if err != nil {
					return err
				}
				for _, account := range accounts {
					if err = m.Context.Engine.YanFireGovernanceProject(roles[world], roles[account]); err != nil {
						return err
					}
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
			for _, account := range accounts {
				m.Context.MarkChanged(account)
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			pushes, err := m.yanFireCurrentPushes(roles[world], s, before)
			if err != nil {
				return message.Result{}, err
			}
			if op == "signTile" {
				notice, err := gameplay.NewYanFireMarkNotice(roles[world], world, s.RoleID)
				if err != nil {
					return message.Result{}, err
				}
				opcode, value, err := notice.Refresh(roles[world])
				if err != nil {
					return message.Result{}, err
				}
				if opcode != 0 {
					pushes = append(pushes, proto.Push{Sequence: -3, OpCode: opcode, Data: value})
					for _, account := range accounts {
						if account != s.Account {
							m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: opcode, Data: notice})
						}
					}
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
