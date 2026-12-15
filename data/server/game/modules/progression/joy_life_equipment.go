package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeEquipment(reg *message.Registry) {
	for _, op := range []string{"tripodDraw", "tripodUpgrade", "equipmentRecycle", "equipmentReplace"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "equipmentRecycle" || op == "equipmentReplace" {
				fields = append(fields, "equipmentId")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life equipment request")}, nil
			}
			id, ok := message.Integer(obj["activityId"])
			equipmentID := int64(0)
			if len(fields) == 2 {
				var valid bool
				equipmentID, valid = message.Integer(obj["equipmentId"])
				ok = ok && valid && equipmentID > 0
			}
			if !ok || (id != gameplay.JoyLifeActivityID && id != gameplay.JoyLifeCivilizationActivityID && id != gameplay.JoyLifeCivilizationAgainActivityID) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life equipment ID")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID {
					return nil, gameplay.Deny("joy life role ownership mismatch")
				}
				if id == gameplay.JoyLifeCivilizationActivityID || id == gameplay.JoyLifeCivilizationAgainActivityID {
					return m.Context.Engine.JoyLifeCivilizationEquipmentCommand(r, op, id, equipmentID)
				}
				return m.Context.Engine.JoyLifeEquipmentCommand(r, op, id, equipmentID)
			})
		})
	}
}
