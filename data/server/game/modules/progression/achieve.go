package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerAchievements(reg *message.Registry) {
	reg.Register("achieve", "activeAchieve", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid achievement request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid achievement id")
			}
			a, err := m.Context.Engine.ActivateAchievement(r, id)
			return map[string]any{"award": a}, err
		})
	})
	reg.Register("achieve", "gainTaskReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			list, ok := q.Data.([]any)
			if !ok || len(list) == 0 || len(list) > 7 {
				return nil, gameplay.Deny("invalid achievement task list")
			}
			targets := make([]gameplay.AchievementTarget, 0, len(list))
			for _, raw := range list {
				obj, err := message.Object(raw)
				if err != nil || len(obj) != 2 {
					return nil, gameplay.Deny("invalid achievement task")
				}
				kind, kindOK := message.Integer(obj["tid"])
				index, indexOK := message.Integer(obj["index"])
				if !kindOK || !indexOK {
					return nil, gameplay.Deny("invalid achievement task integers")
				}
				targets = append(targets, gameplay.AchievementTarget{Type: kind, Index: index})
			}
			return m.Context.Engine.AchievementTasks(r, targets)
		})
	})
}
