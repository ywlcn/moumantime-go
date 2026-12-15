package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampHome(reg *message.Registry, world string) {
	for _, op := range []string{"plotInfo", "sendPlot", "getSendPlotReward", "sendPlotRecord", "getBoxReward", "reputationInfo", "receiveReputationReward"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "sendPlot" {
				fields = append(fields, "plotId", "sendNum")
			}
			if op == "getSendPlotReward" {
				fields = append(fields, "id")
			}
			obj, err := egyptRequest(q, fields...)
			deny := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp home fields")}, nil
			}
			if err != nil {
				return deny()
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "id" {
					id, ok := v.(string)
					if !ok || len(id) > 24 || id == "" {
						return deny()
					}
					args[k] = id
					continue
				}
				n, ok := message.Integer(v)
				if !ok || n <= 0 || n > 9007199254740991 {
					return deny()
				}
				args[k] = n
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampHome(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
