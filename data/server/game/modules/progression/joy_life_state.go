package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeState(reg *message.Registry) {
	reg.Register("joyLife", "stateUpgrade", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life state request")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok || (id != gameplay.JoyLifeActivityID && id != gameplay.JoyLifeCivilizationActivityID && id != gameplay.JoyLifeCivilizationAgainActivityID) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life activity")}, nil
		}
		var snapshot any
		result, er := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if r.ID != s.RoleID {
				return nil, gameplay.Deny("joy life role ownership mismatch")
			}
			if id == gameplay.JoyLifeCivilizationAgainActivityID {
				return m.Context.Engine.JoyLifeSkyRepairUpgrade(r, id)
			}
			if id == gameplay.JoyLifeCivilizationActivityID {
				out, err := m.Context.Engine.JoyLifeCivilizationUpgrade(r, id)
				if err != nil {
					return nil, err
				}
				snapshot, err = m.Context.Engine.JoyLifeCivilizationUserSnapshot(r)
				return out, err
			}
			return m.Context.Engine.JoyLifeStateUpgrade(r, id)
		})
		if er == nil && result.Response.Code == nil && snapshot != nil {
			result.BeforeResponse = append(result.BeforeResponse, proto.Push{Sequence: -3, OpCode: 214187, Data: snapshot})
		}
		return result, er
	})
}
