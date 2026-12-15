package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerAdvancedResearch(reg *message.Registry) {
	for _, module := range []string{"mastery", "craft"} {
		for _, op := range []string{"nodeUpgradeStart", "nodeUpgradeFinish", "speedUpAd", "ageUpgrade"} {
			if module == "craft" && op == "ageUpgrade" {
				continue
			}
			reg.Register(module, op, func(s *message.Session, q proto.Request) (message.Result, error) {
				return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
					args := map[string]any{}
					if q.Data != nil {
						var err error
						args, err = message.Object(q.Data)
						if err != nil {
							return nil, gameplay.Deny("invalid research request")
						}
					}
					var id int64
					var diamond bool
					if op == "nodeUpgradeStart" || op == "ageUpgrade" {
						var ok bool
						id, ok = message.Integer(args["tid"])
						if !ok {
							return nil, gameplay.Deny("invalid research ID")
						}
					}
					if op == "speedUpAd" {
						var ok bool
						diamond, ok = args["useDiamond"].(bool)
						if !ok {
							return nil, gameplay.Deny("invalid research acceleration mode")
						}
					}
					return map[string]any{}, m.Context.Engine.AdvancedResearch(r, module, op, id, diamond)
				})
			})
		}
	}
}
