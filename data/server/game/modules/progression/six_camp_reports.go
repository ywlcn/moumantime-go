package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampReports(reg *message.Registry, world string) {
	for _, op := range []string{"getSelfReport", "getCityReport", "backHome"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := egyptRequest(q, "activityId")
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp report fields")}, nil
			}
			id, ok := message.Integer(obj["activityId"])
			if ok && id == 815 {
				return m.sixCampPeakBattleRequest(world, s, q, op, gameconfig.Row{"activityId": id})
			}
			if !ok || id != 812 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp activity")}, nil
			}
			args := gameconfig.Row{"activityId": id}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				if op == "backHome" {
					data, er = m.Context.Engine.SixCampBackHome(rs[world], rs[s.Account], args)
				} else {
					data, er = m.Context.Engine.SixCampReports(rs[world], rs[s.Account], op, args)
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data}
			if op == "backHome" {
				response.Changed, err = roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
			}
			return message.Result{Response: response}, nil
		})
	}
}
