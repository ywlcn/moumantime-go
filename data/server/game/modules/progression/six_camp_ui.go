package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampUI(reg *message.Registry, world string) {
	for _, op := range []string{"getGroupScoreList"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) != 0 {
				return m.sixCampVariantRequest(world, s, q)
			}
			fields := []string{"activityId", "unionId"}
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
			if args.N("activityId") == 815 {
				return m.sixCampPeakScoreRequest(world, s, q, args)
			}
			var data any
			_, err = m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampGroupScore(rs[world], rs[s.Account], args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data}
			return message.Result{Response: response}, nil
		})
	}
}
