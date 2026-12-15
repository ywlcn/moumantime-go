package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeCombat(reg *message.Registry) {
	m.registerLycheeCombatWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeCombatWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"matchEnemy", "fight", "buyReplenishment", "getEnergyBuyInfo"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee combat arguments")}, nil
			}
			args := gameconfig.Row{}
			if op == "buyReplenishment" || op == "getEnergyBuyInfo" {
				n, ok := message.Integer(q.Data)
				if !ok || n < 1 || n > 9007199254740991 {
					return bad()
				}
				key := "playerId"
				if op == "buyReplenishment" {
					key = "index"
				}
				args[key] = n
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				field := "targetRoleId"
				if op == "matchEnemy" {
					field = "targetUnionId"
				}
				for k := range obj {
					if k != "soldierType" && k != field {
						return bad()
					}
				}
				kind, ok := message.Integer(obj["soldierType"])
				if !ok || kind < 1 || kind > 4 {
					return bad()
				}
				args["soldierType"] = kind
				if op == "matchEnemy" && obj[field] == nil {
					args[field] = int64(0)
				} else {
					n, ok := message.Integer(obj[field])
					if !ok || n < 1 || n > 9007199254740991 {
						return bad()
					}
					args[field] = n
				}
			}
			actual, err := m.unionRankingParticipants(unions, initial)
			if err != nil {
				return message.Result{}, err
			}
			seeds := map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			targetAccount := ""
			if op == "fight" {
				for _, r := range actual {
					if r.ID == args.N("targetRoleId") {
						targetAccount = r.Account
						break
					}
				}
				if targetAccount == "" || targetAccount == s.Account {
					return bad()
				}
				seeds[targetAccount] = func() *storage.Role { return &storage.Role{Account: targetAccount, Attributes: map[string]any{}} }
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(seeds, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("lychee ownership mismatch")
				}
				if er := m.Context.Engine.Sync(actor); er != nil {
					return er
				}
				if targetAccount != "" {
					target := rs[targetAccount]
					if target.ID != args.N("targetRoleId") {
						return gameplay.Deny("lychee defender changed")
					}
					if er := m.Context.Engine.Sync(target); er != nil {
						return er
					}
					for i, r := range actual {
						if r.ID == target.ID {
							actual[i] = target
						}
					}
				}
				var er error
				data, er = m.Context.Engine.LycheeCombat(rs[world], rs[unions], actor, actual, op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			if targetAccount != "" {
				m.Context.MarkChanged(targetAccount)
			}
			if op == "fight" {
				value := data.(map[string]any)
				if value["win"].(bool) {
					target := value["fightInfo"].(gameplay.LycheeFightInfo).TargetUnionID
					registry, er := gameplay.ReadUnions(roles[unions])
					if er != nil {
						return message.Result{}, er
					}
					ledger, er := gameplay.ReadLycheeWorld(roles[world])
					if er != nil {
						return message.Result{}, er
					}
					season := ledger.Servers[gameplay.Get(roles[s.Account], 1061)]
					group := season.Entrants[target].GroupIndex
					push := proto.Push{Sequence: -3, OpCode: 61130104, Data: map[string]any{"targetUnionId": target, "fromUnionId": gameplay.Get(roles[s.Account], 1052), "addCount": value["addCnt"], "decCount": value["decCnt"]}}
					sent := map[string]bool{}
					for id, g := range registry.Guilds {
						if en := season.Entrants[id]; en != nil && en.GroupIndex == group {
							for _, member := range g.Members {
								if member.Account != "" && !sent[member.Account] {
									sent[member.Account] = true
									if member.Account == s.Account {
										m.Context.BroadcastResult(s, []proto.Push{push})
									} else {
										m.Context.Enqueue(member.Account, push)
									}
								}
							}
						}
					}
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
