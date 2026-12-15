package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyProgress(reg *message.Registry) {
	for _, op := range []string{"goRegion", "logPersonal"} {
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "goRegion" {
				keys = append(keys, "regionId", "consumeProp")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos journey progress request")}, nil
			}
			obj, err := egyptRequest(q, keys...)
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok {
				return bad()
			}
			var region int64
			consume := false
			if op == "goRegion" {
				region, ok = message.Integer(obj["regionId"])
				if !ok || region < 1 || region > 7 {
					return bad()
				}
				consume, ok = obj["consumeProp"].(bool)
				if !ok {
					return bad()
				}
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{chaosJourneyPresenceAccount: func() *storage.Role {
				return &storage.Role{ID: 9000000000818, Account: chaosJourneyPresenceAccount, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("chaos role mismatch")
				}
				var er error
				out, er = m.Context.Engine.ChaosJourneyProgress(r, op, activity, region, consume)
				if er != nil {
					return er
				}
				return m.Context.Engine.ChaosJourneyProjectPresence(rs[chaosJourneyPresenceAccount], rs[s.Account], out)
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changes, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changes}}, nil
		})
	}
}

const chaosJourneyPresenceAccount = "\x00system/chaos-presence"
