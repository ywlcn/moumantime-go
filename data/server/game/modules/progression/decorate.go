package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerDecorate(reg *message.Registry) {
	reg.Register("decorate", "figureLevelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid figure upgrade request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid figure token")
			}
			return map[string]any{}, m.Context.Engine.UpgradeFigure(r, id)
		})
	})
	reg.Register("decorate", "changeSex", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("invalid sex change request")
				}
			}
			return map[string]any{}, m.Context.Engine.ChangeLeaderSex(r)
		})
	})
	for _, op := range []string{"unlockBorder", "unlockBubble", "unlockBadge"} {
		op := op
		reg.Register("decorate", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 1 {
					return nil, gameplay.Deny("invalid decoration unlock request")
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid decoration unlock id")
				}
				return map[string]any{}, m.Context.Engine.UnlockDecoration(r, op, id)
			})
		})
	}
	reg.Register("decorate", "updateDecorateTime", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("invalid decoration expiry request")
				}
			}
			m.Context.Engine.ExpireDecorations(r)
			return map[string]any{}, nil
		})
	})
	for _, op := range []string{"useHead", "useBorder", "useBubble", "useBadge", "useTitle"} {
		op := op
		reg.Register("decorate", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 1 {
					return nil, gameplay.Deny("invalid decoration request")
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid decoration id")
				}
				return map[string]any{}, m.Context.Engine.UseDecoration(r, op, id)
			})
		})
	}
}
