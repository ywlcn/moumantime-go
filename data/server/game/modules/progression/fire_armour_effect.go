package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFireArmourEffect(reg *message.Registry) {
	reg.Register("firePowerArmour", "effectLevelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				return nil, gameplay.Deny("unexpected resonance arguments")
			}
			if err := m.Context.Engine.FireArmourEffectLevelUp(r); err != nil {
				return nil, err
			}
			return map[string]any{}, nil
		})
	})
}
