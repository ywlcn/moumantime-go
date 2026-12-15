package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyRumor(reg *message.Registry, world string) {
	reg.Register("chaosJourney", "logRumor", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid rumor request")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok || id != 818 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid rumor activity")}, nil
		}
		var out any
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("rumor role mismatch")
			}
			var er error
			out, er = m.Context.Engine.ChaosJourneyRumor(rs[world], rs[s.Account], id)
			return er
		})
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
