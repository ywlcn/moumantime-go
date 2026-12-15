package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarTraining(reg *message.Registry) {
	for _, op := range []string{"trainLvUp", "soldierLvUp"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid war training arguments")}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			field := "tid"
			if op == "soldierLvUp" {
				field = "soldierType"
			}
			kind, ok := message.Integer(obj[field])
			if !ok || kind < 1 || kind > 4 {
				return bad()
			}
			fast := false
			if op == "trainLvUp" {
				if len(obj) != 1 {
					return bad()
				}
			} else {
				fast, ok = obj["fast"].(bool)
				if !ok || len(obj) != 2 {
					return bad()
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.WarTraining(r, op, kind, fast) })
		})
	}
}
