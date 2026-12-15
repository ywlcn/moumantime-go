package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampAutoSpeed(reg *message.Registry, world string) {
	for _, op := range []string{"autoSpeedUp", "backAutoSpeedUp", "getSpeedUpRecord"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "autoSpeedUp" {
				fields = append(fields, "autoSpeedUp", "count", "maxMoveTime")
			}
			obj, err := egyptRequest(q, fields...)
			deny := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp automatic item fields")}, nil
			}
			if err != nil {
				return deny()
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "autoSpeedUp" {
					enabled, ok := v.(bool)
					if !ok {
						return deny()
					}
					args[k] = enabled
					continue
				}
				n, ok := message.Integer(v)
				if !ok || n < 0 || n > 9007199254740991 {
					return deny()
				}
				args[k] = n
			}
			if args.N("activityId") == 815 {
				return m.sixCampPeakBattleRequest(world, s, q, "peak"+op, args)
			}
			var data any
			advance := op == "autoSpeedUp" && (args.N("count") > 0 || args["autoSpeedUp"] == true)
			roles, err := m.sixCampWorldTransaction(world, s.Account, advance, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampAutoSpeed(rs[world], rs[s.Account], op, args)
				if er != nil || !advance {
					return er
				}
				players := []*storage.Role{}
				for acc, r := range rs {
					if acc != world {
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
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
