package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampBattle(reg *message.Registry, world string) {
	reg.Register("sixCamp", "fight", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId", "tileTid")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp fight fields")}, nil
		}
		args := gameconfig.Row{}
		for _, k := range []string{"activityId", "tileTid"} {
			n, ok := message.Integer(obj[k])
			if !ok || n <= 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp fight number")}, nil
			}
			args[k] = n
		}
		if args.N("activityId") == 815 {
			return m.sixCampPeakBattleRequest(world, s, q, "fight", args)
		}
		var data any
		_, err = m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("six camp role ownership mismatch")
			}
			var er error
			data, er = m.Context.Engine.SixCampBattleQuery(rs[world], rs[s.Account], args)
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
