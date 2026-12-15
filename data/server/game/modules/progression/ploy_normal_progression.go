package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPloyNormalProgression(reg *message.Registry) {
	for _, op := range []string{"ployDraw", "ployDeduce", "ployIllustrateLevelUp", "ployResonance", "migrateDeduce"} {
		reg.Register("ploy", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				args := map[string]any{}
				if q.Data != nil {
					var err error
					args, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid strategy progression request")
					}
				}
				switch op {
				case "ployDraw":
					count, ok := message.Integer(args["count"])
					ad, valid := args["isAdCnt"].(bool)
					if !ok || !valid || len(args) != 2 {
						return nil, gameplay.Deny("invalid strategy draw fields")
					}
					return m.Context.Engine.PloyDraw(r, count, ad)
				case "ployResonance", "migrateDeduce":
					if len(args) != 0 {
						return nil, gameplay.Deny("unexpected strategy progression arguments")
					}
					if op == "migrateDeduce" {
						return m.Context.Engine.PloyMigrateDeduce(r)
					}
					return map[string]any{}, m.Context.Engine.PloyResonance(r)
				default:
					id, ok := message.Integer(args["tid"])
					if !ok || id < 1 {
						return nil, gameplay.Deny("invalid strategy tid")
					}
					if op == "ployDeduce" {
						if len(args) != 1 {
							return nil, gameplay.Deny("unexpected deduction arguments")
						}
						return map[string]any{}, m.Context.Engine.PloyDeduce(r, id)
					}
					target, ok := message.Integer(args["targetLevel"])
					if !ok || len(args) != 2 {
						return nil, gameplay.Deny("invalid collection target")
					}
					return map[string]any{}, m.Context.Engine.PloyIllustrate(r, id, target)
				}
			})
		})
	}
}
