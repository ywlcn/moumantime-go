package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampPeakCheer(reg *message.Registry, world string) {
	for _, op := range []string{"getCheerData", "cheer"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "cheer" {
				fields = append(fields, "unionId")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak support fields")}, nil
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				if !ok || n <= 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak support value")}, nil
				}
				args[k] = n
			}
			if args.N("activityId") != 815 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak support activity")}, nil
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("peak support role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampPeakCheer(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
