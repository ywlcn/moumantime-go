package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeHistory(reg *message.Registry) {
	m.registerLycheeHistoryWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeHistoryWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"getUnionAttackInfo", "getUnionDefendInfo", "getLogList"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee history arguments")}, nil
			}
			var unionID, typ int64
			if op == "getLogList" {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 2 {
					return bad()
				}
				n, ok := message.Integer(obj["unionId"])
				if !ok || n < 1 || n > 9007199254740991 {
					return bad()
				}
				unionID = n
				n, ok = message.Integer(obj["type"])
				if !ok || n < 1 || n > 2 {
					return bad()
				}
				typ = n
			} else {
				n, ok := message.Integer(q.Data)
				if !ok || n < 1 || n > 9007199254740991 {
					return bad()
				}
				unionID = n
			}
			actual, err := m.unionRankingParticipants(unions, initial)
			if err != nil {
				return message.Result{}, err
			}
			var data any
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("lychee ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.LycheeHistory(rs[world], rs[unions], r, actual, op, unionID, typ)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		})
	}
}
