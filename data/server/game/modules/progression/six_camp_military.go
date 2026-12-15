package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampMilitary(reg *message.Registry, world string) {
	for _, op := range []string{"syncPower", "summon", "useCavalryItem"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) > 0 {
				return m.sixCampVariantRequest(world, s, q)
			}
			fields := []string{"activityId"}
			if op == "summon" {
				fields = append(fields, "summonList")
			}
			if op == "useCavalryItem" {
				fields = append(fields, "useCount")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp fields")}, nil
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "summonList" {
					list, ok := v.([]any)
					if !ok || len(list) == 0 || len(list) > 16 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid summon list")}, nil
					}
					clean := []any{}
					for _, item := range list {
						row, ok := item.(map[string]any)
						if !ok || len(row) != 2 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid summon item")}, nil
						}
						kind, ok1 := message.Integer(row["soldierType"])
						count, ok2 := message.Integer(row["count"])
						if !ok1 || !ok2 || kind < 1 || count < 0 || count > 9007199254740991 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid summon number")}, nil
						}
						clean = append(clean, map[string]any{"soldierType": kind, "count": count})
					}
					args[k] = clean
					continue
				}
				n, ok := message.Integer(v)
				if !ok || n < 1 || n > 9007199254740991 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp number")}, nil
				}
				args[k] = n
			}
			if args.N("activityId") == gameplay.SixCampPeakActivityID {
				return m.sixCampPeakMapRequest(world, s, q, op, args)
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampMilitary(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data}
			if op == "syncPower" || op == "summon" || op == "useCavalryItem" {
				response.Changed, err = roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				m.Context.MarkChanged(s.Account)
			}
			return message.Result{Response: response}, nil
		})
	}
}
