package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerHelperOpinion(reg *message.Registry) {
	for _, op := range []string{"start", "collect", "gainAward", "watchAd"} {
		reg.Register("helper", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				if q.Data != nil {
					var err error
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid helper request")
					}
				}
				if op == "start" {
					open, ok := obj["open"].(bool)
					if len(obj) != 1 || !ok {
						return nil, gameplay.Deny("invalid helper start request")
					}
					return map[string]any{}, m.Context.Engine.StartHelper(r, open)
				}
				if len(obj) != 0 {
					return nil, gameplay.Deny("unexpected helper arguments")
				}
				switch op {
				case "collect":
					return map[string]any{}, m.Context.Engine.CollectHelper(r)
				case "gainAward":
					return m.Context.Engine.ClaimHelperAward(r)
				default:
					return map[string]any{}, m.Context.Engine.HelperWatchAd(r)
				}
			})
		})
	}
	reg.Register("opinion", "gainSatisfactionAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid satisfaction request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid satisfaction reward id")
			}
			return m.Context.Engine.ClaimSatisfaction(r, id)
		})
	})
}
