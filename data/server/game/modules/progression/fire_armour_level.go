package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFireArmourLevel(reg *message.Registry) {
	reg.Register("firePowerArmour", "levelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil || len(v) != 1 {
				return nil, gameplay.Deny("invalid fire armour request")
			}
			kind, ok := message.Integer(v["type"])
			if !ok {
				return nil, gameplay.Deny("invalid fire armour type")
			}
			return m.Context.Engine.FireArmourLevelUp(r, kind)
		})
	})
}
