package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeRoom(reg *message.Registry) {
	m.registerLycheeRoomWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeRoomWorld(reg *message.Registry, world, unions string, initUnions func() *storage.Role) {
	for _, op := range []string{"enter", "selectLine", "donateBaseData", "donate", "exitRoom"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := gameconfig.Row{}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee arguments")}, nil
			}
			if op == "selectLine" {
				n, ok := message.Integer(q.Data)
				if !ok || n < 1 {
					return bad()
				}
				args["line"] = n
			} else {
				obj := map[string]any{}
				if q.Data != nil {
					var er error
					obj, er = message.Object(q.Data)
					if er != nil {
						return bad()
					}
				}
				fields := []string{}
				if op == "enter" {
					fields = []string{"index", "enterFlag"}
				}
				if op == "donate" {
					fields = []string{"type", "count"}
				}
				if len(obj) != len(fields) {
					return bad()
				}
				for _, f := range fields {
					v, exists := obj[f]
					if !exists {
						return bad()
					}
					if f == "enterFlag" {
						b, ok := v.(bool)
						if !ok {
							return bad()
						}
						args[f] = b
					} else {
						n, ok := message.Integer(v)
						if !ok || n < 0 || n > 10000 {
							return bad()
						}
						args[f] = n
					}
				}
			}
			actual, err := m.unionRankingParticipants(unions, initUnions)
			if err != nil {
				return message.Result{}, err
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initUnions, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("lychee ownership mismatch")
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				var er error
				data, er = m.Context.Engine.LycheeRoom(rs[world], rs[unions], r, actual, op, args)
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
			if op == "selectLine" {
				registry, er := gameplay.ReadUnions(roles[unions])
				if er != nil {
					return message.Result{}, er
				}
				worldData, er := gameplay.ReadLycheeWorld(roles[world])
				if er != nil {
					return message.Result{}, er
				}
				guild := registry.ForRole(s.RoleID)
				if guild != nil {
					entrant := worldData.Servers[gameplay.Get(roles[s.Account], 1061)].Entrants[guild.ID]
					for _, peer := range registry.Guilds {
						if other := worldData.Servers[gameplay.Get(roles[s.Account], 1061)].Entrants[peer.ID]; other != nil && other.GroupIndex == entrant.GroupIndex {
							for _, member := range peer.Members {
								if member.Account != "" {
									m.Context.Enqueue(member.Account, proto.Push{Sequence: -3, OpCode: 61130102, Data: map[string]any{"unionId": guild.ID, "roomIndex": entrant.GroupIndex, "lineId": args.N("line")}})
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
