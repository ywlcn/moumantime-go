package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBuildGames(reg *message.Registry) {
	for _, op := range []string{"finish", "receiveReward"} {
		reg.Register("buildGame", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				want := 1
				if op == "finish" {
					want = 2
				}
				if err != nil || len(obj) != want {
					return nil, gameplay.Deny("invalid building game request")
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid building game id")
				}
				if op == "finish" {
					win, ok := obj["win"].(bool)
					if !ok {
						return nil, gameplay.Deny("invalid building game result")
					}
					return map[string]any{}, m.Context.Engine.FinishBuildGame(r, id, win)
				}
				return m.Context.Engine.ReceiveBuildGameReward(r, id)
			})
		})
	}
}
