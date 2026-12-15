package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampBase(reg *message.Registry, world string) {
	for _, op := range []string{"playerBaseData", "getGroupList", "enter", "ping"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) > 0 {
				return m.sixCampVariantRequest(world, s, q)
			}
			fields := []string{"activityId"}
			if op != "playerBaseData" {
				fields = append(fields, "floorId", "groupId")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp fields")}, nil
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				n, ok := message.Integer(v)
				if !ok || n < 1 || n > 9007199254740991 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp number")}, nil
				}
				args[k] = n
			}
			if op == "getGroupList" {
				data, er := m.sixCampGroupDetail(world, s.Account, s.RoleID, args)
				if er != nil {
					if gameplay.IsRefusal(er) {
						return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
					}
					return message.Result{}, er
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
			}
			if op == "playerBaseData" && args.N("activityId") == gameplay.SixCampPeakActivityID {
				return m.sixCampPeakRequest(world, s, q, op)
			}
			if args.N("activityId") == gameplay.SixCampPeakActivityID {
				return m.sixCampPeakMapRequest(world, s, q, op, args)
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, op == "enter" || op == "ping", map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampBase(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data}
			if op == "enter" || op == "ping" {
				response.Changed, err = roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				m.Context.MarkChanged(s.Account)
				if err = m.sixCampQueueMarches(roles[world], roles[s.Account], world); err != nil {
					return message.Result{}, err
				}
			}
			return message.Result{Response: response}, nil
		})
	}
}
