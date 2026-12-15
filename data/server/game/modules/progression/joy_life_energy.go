package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeEnergy(reg *message.Registry) {
	reg.Register("joyLife", "energyUse", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId", "count")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life energy request")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		count, valid := message.Integer(obj["count"])
		if !ok || !valid || (id != gameplay.JoyLifeActivityID && id != gameplay.JoyLifeCivilizationActivityID && id != gameplay.JoyLifeCivilizationAgainActivityID) || count < 1 || count > 1000 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life energy values")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if r.ID != s.RoleID {
				return nil, gameplay.Deny("joy life role ownership mismatch")
			}
			if id == gameplay.JoyLifeCivilizationActivityID || id == gameplay.JoyLifeCivilizationAgainActivityID {
				return m.Context.Engine.JoyLifeCivilizationEnergyUse(r, id, count)
			}
			return m.Context.Engine.JoyLifeEnergyUse(r, id, count)
		})
	})
}
