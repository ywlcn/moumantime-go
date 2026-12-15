package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampAutoSummon(reg *message.Registry, world string) {
	for _, op := range []string{"setAutoSummon", "setAutoMove"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := egyptRequest(q, "activityId", "soldierType", "auto")
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid automatic summon fields")}, nil
			}
			id, ok1 := message.Integer(obj["activityId"])
			kind, ok2 := message.Integer(obj["soldierType"])
			enabled, ok3 := obj["auto"].(bool)
			if !ok1 || !ok2 || !ok3 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid automatic summon values")}, nil
			}
			if id == 815 {
				return m.sixCampPeakBattleRequest(world, s, q, op, gameconfig.Row{"activityId": id, "soldierType": kind, "auto": enabled})
			}
			rs, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role mismatch")
				}
				var er error
				if op == "setAutoMove" {
					_, er = m.Context.Engine.SixCampAutoMove(rs[world], rs[s.Account], id, kind, enabled)
				} else {
					_, er = m.Context.Engine.SixCampAutoSummon(rs[world], rs[s.Account], id, kind, enabled)
				}
				if er != nil {
					return er
				}
				players := []*storage.Role{}
				for account, r := range rs {
					if account != world {
						players = append(players, r)
					}
				}
				return m.Context.Engine.SixCampGroupClock(rs[world], rs[s.Account], players)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			changes, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Changed: changes}}, nil
		})
	}
}
