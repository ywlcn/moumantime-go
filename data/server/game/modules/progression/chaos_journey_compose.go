package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCompose(reg *message.Registry) {
	reg.Register("chaosJourney", "compose", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		activity, ok := message.Integer(obj["activityId"])
		if err != nil || !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos compose request")}, nil
		}
		var out any
		rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			r := rs[s.Account]
			if r.ID != s.RoleID {
				return gameplay.Deny("chaos role mismatch")
			}
			var er error
			out, er = m.Context.Engine.ChaosJourneyCompose(r, activity)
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
		m.Context.MarkChanged(s.Account)
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	})
}
