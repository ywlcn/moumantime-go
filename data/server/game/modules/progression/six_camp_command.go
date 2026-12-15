package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampCommand(reg *message.Registry, world string) {
	for _, op := range []string{"setCommander", "setStrategicObj"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			invalid := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp command fields")}, nil
			}
			if err != nil {
				return invalid()
			}
			args := gameconfig.Row{}
			id, ok := message.Integer(obj["activityId"])
			if !ok || (id != 812 && id != 815) {
				return invalid()
			}
			args["activityId"] = id
			if op == "setCommander" {
				if len(obj) != 2 {
					return invalid()
				}
				list, ok := obj["commanderList"].([]any)
				if !ok || len(list) > 2 {
					return invalid()
				}
				ids := []any{}
				for _, raw := range list {
					id, ok := message.Integer(raw)
					if !ok || id <= 0 || id > 90071992547 {
						return invalid()
					}
					ids = append(ids, id)
				}
				args["commanderList"] = ids
			} else {
				if len(obj) != 4 && len(obj) != 5 {
					return invalid()
				}
				tile, ok := message.Integer(obj["tileTid"])
				kind, ok2 := message.Integer(obj["type"])
				text, ok3 := obj["text"].(string)
				if !ok || !ok2 || !ok3 {
					return invalid()
				}
				args["tileTid"], args["type"], args["text"] = tile, kind, text
				if raw, exists := obj["tileList"]; exists {
					list, ok := raw.([]any)
					if !ok || len(list) != 3 {
						return invalid()
					}
					ids := []any{}
					for _, raw := range list {
						id, ok := message.Integer(raw)
						if !ok {
							return invalid()
						}
						ids = append(ids, id)
					}
					args["tileList"] = ids
				} else if len(obj) != 4 {
					return invalid()
				}
			}
			if id == 815 {
				return m.sixCampPeakBattleRequest(world, s, q, "peak"+op, args)
			}
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role mismatch")
				}
				return m.Context.Engine.SixCampCommandApply(rs[world], rs[s.Account], op, args)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			attrs, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: nil, Changed: attrs}}, nil
		})
	}
}
