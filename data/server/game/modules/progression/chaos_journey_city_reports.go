package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityReports(reg *message.Registry, world string) {
	for _, op := range []string{"cityWarReport", "cityWarUnionContribution"} {
		op := op
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			key := "type"
			if op == "cityWarUnionContribution" {
				key = "unionId"
			}
			obj, err := egyptRequest(q, "activityId", key)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos city report request")}, nil
			}
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok {
				return bad()
			}
			value, ok := message.Integer(obj[key])
			if !ok {
				return bad()
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("chaos report role mismatch")
				}
				var er error
				out, er = m.Context.Engine.ChaosJourneyCityReports(rs[world], rs[s.Account], activity, value, op)
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
