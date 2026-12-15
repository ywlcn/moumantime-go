package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireBattle(reg *message.Registry) {
	m.registerYanFireBattleWorld(reg, unionAccount)
}
func (m *Module) registerYanFireBattleWorld(reg *message.Registry, world string) {
	for _, op := range []string{"enter", "syncPower", "ping", "summon", "move", "getTileInfoList"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire battle arguments")}, nil
			}
			args := gameplay.YanFireBattleArgs{}
			integer := func(v any) (int64, bool) {
				n, ok := message.Integer(v)
				return n, ok && n >= 0 && n <= 9007199254740991
			}
			list := func(v any) ([]int64, bool) {
				a, ok := v.([]any)
				if !ok || len(a) > 200 {
					return nil, false
				}
				out := []int64{}
				for _, x := range a {
					n, ok := integer(x)
					if !ok || n <= 0 {
						return nil, false
					}
					out = append(out, n)
				}
				return out, true
			}
			var ok bool
			if op == "enter" || op == "syncPower" || op == "ping" {
				args.ActivityID, ok = integer(q.Data)
				if !ok {
					return bad()
				}
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				args.ActivityID, ok = integer(obj["activityId"])
				if !ok {
					return bad()
				}
				switch op {
				case "getTileInfoList":
					if len(obj) != 3 {
						return bad()
					}
					args.Tiles, ok = list(obj["tileTidList"])
					if !ok {
						return bad()
					}
					args.MyTile, ok = integer(obj["myTileTid"])
					if !ok {
						return bad()
					}
				case "move":
					if len(obj) != 4 {
						return bad()
					}
					args.SoldierType, ok = integer(obj["soldierType"])
					if !ok {
						return bad()
					}
					args.Path, ok = list(obj["pathList"])
					if !ok {
						return bad()
					}
					args.HomePath, ok = list(obj["homePathList"])
					if !ok {
						return bad()
					}
				case "summon":
					if len(obj) != 2 {
						return bad()
					}
					raw, ok := obj["summonList"].([]any)
					if !ok || len(raw) == 0 || len(raw) > 4 {
						return bad()
					}
					args.Summons = map[int64]int64{}
					for _, entry := range raw {
						row, err := message.Object(entry)
						if err != nil || len(row) != 2 {
							return bad()
						}
						kind, ok := integer(row["soldierType"])
						if !ok || kind < 1 || kind > 4 {
							return bad()
						}
						count, ok := integer(row["count"])
						if !ok || count == 0 || args.Summons[kind] != 0 {
							return bad()
						}
						args.Summons[kind] = count
					}
				}
			}
			if args.ActivityID != gameplay.YanFireActivityID {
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
				data, err = m.Context.Engine.YanFireBattleCommand(roles[world], actor, op, args)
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
