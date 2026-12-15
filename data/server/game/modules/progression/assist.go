package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerAssist(reg *message.Registry) {
	for _, op := range []string{"peopleChange", "learnLvUp", "setSelectRate", "select", "dismiss", "replace", "nameActive"} {
		op := op
		reg.Register("assist", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				arg := int64(0)
				var ids []int64
				auto := false
				if op != "peopleChange" && op != "learnLvUp" {
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid assist request")
					}
					if op == "dismiss" {
						ids, err = integers(v["selectSlots"])
						if err != nil {
							return nil, err
						}
					} else {
						key := map[string]string{"select": "count", "setSelectRate": "count", "replace": "selectSlot", "nameActive": "tid"}[op]
						var ok bool
						arg, ok = message.Integer(v[key])
						// FirstMeet auto-confirm sends nameActive({}) to flush every
						// pending NameCanUnlock flag; treat missing tid as batch.
						if !ok {
							if op == "nameActive" && v[key] == nil && len(v) == 0 {
								arg = 0
							} else {
								return nil, gameplay.Deny("invalid assist argument")
							}
						}
						if op == "select" {
							auto, ok = v["auto"].(bool)
							if !ok {
								return nil, gameplay.Deny("invalid automatic selection flag")
							}
						}
					}
				}
				return m.Context.Engine.Assist(r, op, arg, ids, auto)
			})
		})
	}
}
