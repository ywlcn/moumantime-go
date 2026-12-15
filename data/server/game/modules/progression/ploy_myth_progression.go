package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPloyMythProgression(reg *message.Registry) {
	for _, op := range []string{"mythFrontLvUp", "mythPloyLevelUp", "mythAuxiliaryLvUp", "mythPloyReset", "economyPloyGetStates", "economyPloyUseSkill", "economyPloyClaimMythReward"} {
		reg.Register("ploy", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				args := map[string]any{}
				if q.Data != nil {
					var err error
					args, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid mythic strategy request")
					}
				}
				if op == "economyPloyGetStates" {
					if len(args) != 0 {
						return nil, gameplay.Deny("unexpected economic strategy arguments")
					}
					return m.Context.Engine.PloyEconomyGetStates(r)
				}
				id, ok := message.Integer(args["tid"])
				if !ok || id < 1 || len(args) != 1 {
					return nil, gameplay.Deny("invalid mythic strategy tid")
				}
				switch op {
				case "mythFrontLvUp":
					return map[string]any{}, m.Context.Engine.PloyMythFront(r, id)
				case "mythPloyLevelUp":
					return map[string]any{}, m.Context.Engine.PloyMythLevelUp(r, id)
				case "mythAuxiliaryLvUp":
					return map[string]any{}, m.Context.Engine.PloyMythAuxiliary(r, id)
				case "mythPloyReset":
					return m.Context.Engine.PloyMythReset(r, id)
				case "economyPloyUseSkill":
					return m.Context.Engine.PloyEconomyUse(r, id)
				default:
					return m.Context.Engine.PloyEconomyClaim(r, id)
				}
			})
		})
	}
}
