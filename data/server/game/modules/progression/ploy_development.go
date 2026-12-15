package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPloyDevelopment(reg *message.Registry) {
	for _, op := range []string{"combinePloy", "batchCombinePloy", "ploySlotLevelUp", "equipPloy"} {
		reg.Register("ploy", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				args := map[string]any{}
				if q.Data != nil {
					var err error
					args, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid strategy request")
					}
				}
				if op == "batchCombinePloy" {
					if len(args) != 0 {
						return nil, gameplay.Deny("unexpected batch combine arguments")
					}
					return map[string]any{}, m.Context.Engine.PloyCombine(r, 0, 0, true)
				}
				field := "tid"
				if op == "ploySlotLevelUp" {
					field = "childType"
				}
				id, ok := message.Integer(args[field])
				if !ok || id < 1 {
					return nil, gameplay.Deny("invalid strategy identifier")
				}
				if op == "ploySlotLevelUp" {
					if len(args) != 1 {
						return nil, gameplay.Deny("unexpected study arguments")
					}
					return map[string]any{}, m.Context.Engine.PloySlotLevelUp(r, id)
				}
				lv, ok := message.Integer(args["level"])
				if !ok || lv < 1 || len(args) != 2 {
					return nil, gameplay.Deny("invalid strategy level")
				}
				if op == "equipPloy" {
					return map[string]any{}, m.Context.Engine.PloyEquip(r, id, lv)
				}
				return map[string]any{}, m.Context.Engine.PloyCombine(r, id, lv, false)
			})
		})
	}
}
