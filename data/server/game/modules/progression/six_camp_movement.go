package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) sixCampQueueMarches(shared, actor *storage.Role, world string) error {
	mapNotice, er := m.Context.Engine.SixCampTileNotification(shared, actor, world)
	if er != nil {
		return er
	}
	if mapNotice != nil {
		m.Context.Enqueue(actor.Account, proto.Push{Sequence: -3, OpCode: 10230001, Data: mapNotice})
	}
	notices, err := m.Context.Engine.SixCampMarchNotifications(shared, actor.ID, world)
	if err != nil {
		return err
	}
	for _, n := range notices {
		m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: 10230002, Data: n.Data})
	}
	return nil
}
func (m *Module) registerSixCampMovement(reg *message.Registry, world string) {
	for _, op := range []string{"move", "speedUp"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) > 0 {
				return m.sixCampVariantRequest(world, s, q)
			}
			fields := []string{"activityId", "soldierType"}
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
				if field == "pathList" || field == "homePathList" {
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
				return m.sixCampPeakMovementRequest(world, s, q, op, args)
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampMove(rs[world], rs[s.Account], op, args)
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
