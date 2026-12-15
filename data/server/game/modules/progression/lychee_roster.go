package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLycheeRoster(reg *message.Registry) {
	m.registerLycheeRosterWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeRosterWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"getUnionList", "getMemberList"} {
		reg.Register("lychee", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var unionID int64
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee roster arguments")}, nil
				}
			}
			if op == "getMemberList" {
				n, ok := message.Integer(obj["unionId"])
				if !ok || n < 1 || len(obj) != 1 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid lychee union")}, nil
				}
				unionID = n
			} else if len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected lychee roster fields")}, nil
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
				data, er = m.Context.Engine.LycheeRoster(rs[world], rs[unions], r, actual, unionID)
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
