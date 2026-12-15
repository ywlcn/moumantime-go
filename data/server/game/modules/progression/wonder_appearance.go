package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderAppearance(reg *message.Registry) {
	reg.Register("wonder", "buildWonder", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			o, err := message.Object(q.Data)
			if err != nil || len(o) != 1 {
				return nil, gameplay.Deny("invalid wonder build request")
			}
			id, ok := message.Integer(o["tid"])
			if !ok || id <= 0 {
				return nil, gameplay.Deny("invalid wonder build id")
			}
			if err = m.Context.Engine.BuildWonder(r, id); err != nil {
				return nil, err
			}
			return map[string]any{}, nil
		})
	})
	for _, op := range []string{"startVisit", "finishVisit", "startBatchVisit"} {
		op := op
		reg.Register("wonder", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				var n int64
				if op == "startBatchVisit" {
					var ok bool
					n, ok = message.Integer(q.Data)
					if !ok {
						return nil, gameplay.Deny("invalid wonder batch integer")
					}
				} else if q.Data != nil {
					return nil, gameplay.Deny("unexpected wonder visit arguments")
				}
				return m.Context.Engine.WonderVisit(r, op, n)
			})
		})
	}

	reg.Register("wonder", "getAchievementReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid wonder achievement request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok || id <= 0 {
				return nil, gameplay.Deny("invalid wonder achievement id")
			}
			return m.Context.Engine.WonderAchievementReward(r, id)
		})
	})
	reg.Register("wonder", "popularityLvUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				return nil, gameplay.Deny("unexpected wonder popularity argument")
			}
			if err := m.Context.Engine.WonderPopularityLevelUp(r); err != nil {
				return nil, err
			}
			return map[string]any{}, nil
		})
	})
	reg.Register("wonder", "setUseWonder", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return nil, gameplay.Deny("invalid wonder appearance request")
			}
			id, a := message.Integer(obj["wonderTid"])
			mapID, b := message.Integer(obj["mapType"])
			if !a || !b {
				return nil, gameplay.Deny("invalid wonder appearance integer")
			}
			return map[string]any{}, m.Context.Engine.SetWonderAppearance(r, id, mapID)
		})
	})
}
