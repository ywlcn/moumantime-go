package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampPreTeam(reg *message.Registry, world string) {
	for _, op := range []string{"setPre"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId", "soldierType", "quit"}
			if op == "move" {
				fields = append(fields, "pathList", "homePathList")
			}
			obj, err := egyptRequest(q, fields...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp movement fields")}, nil
			}
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, field := range fields {
				v := obj[field]
				if field == "quit" {
					b, ok := v.(bool)
					if !ok {
						return bad()
					}
					args[field] = b
				} else if field == "pathList" || field == "homePathList" {
					ids, er := integers(v)
					if er != nil || (field == "pathList" && len(ids) == 0) || len(ids) > 500 {
						return bad()
					}
					raw := []any{}
					for _, id := range ids {
						if id <= 0 {
							return bad()
						}
						raw = append(raw, id)
					}
					args[field] = raw
				} else {
					n, ok := message.Integer(v)
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad()
					}
					args[field] = n
				}
			}
			if args.N("activityId") == 815 {
				return m.sixCampPeakBattleRequest(world, s, q, "peakSetPre", args)
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampSetPre(rs[world], rs[s.Account], args)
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
			m.Context.MarkChanged(s.Account)
			if err = m.sixCampQueueMarches(roles[world], roles[s.Account], world); err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
