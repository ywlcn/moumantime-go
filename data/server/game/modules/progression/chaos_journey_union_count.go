package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyUnionRegionCount(reg *message.Registry, world string) {
	reg.Register("chaosJourney", "unionRegionCount", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos union region count request")}, nil
		}
		if err != nil {
			return bad()
		}
		activity, ok := message.Integer(obj["activityId"])
		if !ok || activity != 818 {
			return bad()
		}
		var out any
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{
			world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			},
			chaosJourneyPresenceAccount: func() *storage.Role {
				return &storage.Role{ID: 9000000000818, Account: chaosJourneyPresenceAccount, Attributes: map[string]any{}}
			},
			s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
		}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("chaos region count role mismatch")
			}
			var er error
			out, er = m.Context.Engine.ChaosJourneyUnionRegionCount(rs[world], rs[chaosJourneyPresenceAccount], rs[s.Account], activity)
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
