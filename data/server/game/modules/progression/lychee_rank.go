package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeRank(reg *message.Registry) {
	m.registerLycheeRankWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeRankWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"getRank", "getScoreDetail", "getRankReward", "worship"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee rank arguments")}, nil
			}
			var unionID, kind, group int64
			switch op {
			case "worship":
				if q.Data != nil {
					obj, er := message.Object(q.Data)
					if er != nil || len(obj) != 0 {
						return bad()
					}
				}
			case "getRankReward":
				n, ok := message.Integer(q.Data)
				if !ok || (n != 1 && n != 3) {
					return bad()
				}
				kind = n
			case "getScoreDetail":
				obj, er := message.Object(q.Data)
				if er != nil || len(obj) != 1 {
					return bad()
				}
				n, ok := message.Integer(obj["unionId"])
				if !ok || n < 1 || n > 9007199254740991 {
					return bad()
				}
				unionID = n
			case "getRank":
				obj, er := message.Object(q.Data)
				if er != nil {
					return bad()
				}
				for key := range obj {
					if key != "rankType" && key != "group" {
						return bad()
					}
				}
				n, ok := message.Integer(obj["rankType"])
				if !ok || n < 1 || n > 6 {
					return bad()
				}
				kind = n
				if obj["group"] != nil {
					n, ok = message.Integer(obj["group"])
					if !ok || n < 1 || n > 9007199254740991 {
						return bad()
					}
					group = n
				}
			}
			actual, err := m.unionRankingParticipants(unions, initial)
			if err != nil {
				return message.Result{}, err
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("lychee ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.LycheeRank(rs[world], rs[unions], r, actual, op, kind, group, unionID)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data}
			if op == "getRankReward" || op == "worship" {
				dt, er := roles[s.Account].Snapshot()
				if er != nil {
					return message.Result{}, er
				}
				response.Changed = dt
				m.Context.MarkChanged(s.Account)
			}
			return message.Result{Response: response}, nil
		})
	}
}
