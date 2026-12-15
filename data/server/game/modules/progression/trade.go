package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTrade(reg *message.Registry) {
	for _, op := range []string{"unlockBuild", "mission", "chapter", "trade", "settle", "settleAward", "instantGrant", "getcoin", "setAutoUseWorkCard", "stashWorkCard", "backStashWorkCard", "getUseWorkCardRecord", "unlockProduct", "gainAchieveAward"} {
		reg.Register("trade", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				args := map[string]any{}
				if q.Data != nil {
					var err error
					args, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid trade request")
					}
				}
				fields := []string{}
				switch op {
				case "unlockBuild", "mission", "chapter", "unlockProduct", "gainAchieveAward":
					fields = []string{"tid"}
				case "instantGrant":
					fields = []string{"type", "count"}
				case "stashWorkCard", "backStashWorkCard":
					fields = []string{"count"}
				}
				for _, field := range fields {
					v, ok := message.Integer(args[field])
					if !ok {
						return nil, gameplay.Deny("invalid trade integer")
					}
					args[field] = v
				}
				return m.Context.Engine.Trade(r, op, args)
			})
		})
	}
}
