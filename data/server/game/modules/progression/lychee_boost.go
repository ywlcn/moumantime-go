package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeBoost(reg *message.Registry) {
	m.registerLycheeBoostWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeBoostWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"speedUp", "interfere", "getPlayerSpeedInfo"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee boost arguments")}, nil
			}
			args := gameconfig.Row{}
			if op == "getPlayerSpeedInfo" {
				id, ok := message.Integer(q.Data)
				if !ok || id < 1 || id > 9007199254740991 {
					return bad()
				}
				args["playerId"] = id
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				fields := []string{"itemId", "cnt"}
				if op == "interfere" {
					fields = append(fields, "targetUnionId")
				}
				if len(fields) != len(obj) {
					return bad()
				}
				for _, field := range fields {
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
			var data any
			var buff *gameplay.LycheeSpeedBuff
			var target int64
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("lychee ownership mismatch")
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				var er error
				data, buff, target, er = m.Context.Engine.LycheeBoost(rs[world], rs[unions], r, actual, op, args)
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
			if buff != nil {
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
				for id, g := range registry.Guilds {
					if en := season.Entrants[id]; en != nil && en.GroupIndex == group {
						for _, member := range g.Members {
							if member.Account != "" {
								m.Context.Enqueue(member.Account, proto.Push{Sequence: -3, OpCode: 61130101, Data: map[string]any{"targetUnionId": target, "buffInfo": buff}})
							}
						}
					}
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
