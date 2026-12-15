//go:build fire_armour_candidate

package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFireArmourResonance(reg *message.Registry) {
	for _, op := range []string{"giantLevelUp", "effectLevelUp"} {
		reg.Register("firePowerArmour", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid resonance fields")}, nil
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.FireArmourResonance(r, op) })
		})
	}
}
