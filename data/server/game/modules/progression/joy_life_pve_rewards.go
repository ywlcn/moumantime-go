package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeEvents(reg *message.Registry) {
	for _, op := range []string{"eventAwardGet", "eventAwardAutoGet", "subsectionGet"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId", "missionId"}
			if op == "subsectionGet" {
				fields = append(fields, "subsectionVal")
			} else {
				fields = append(fields, "x", "y", "optionNum")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life event request")}, nil
			}
			values := map[string]int64{}
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid event integer")}, nil
				}
				values[k] = n
			}
			option := values["optionNum"]
			if op == "subsectionGet" {
				option = values["subsectionVal"]
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID {
					return nil, gameplay.Deny("joy life role ownership mismatch")
				}
				if values["activityId"] == gameplay.JoyLifeCivilizationActivityID || values["activityId"] == gameplay.JoyLifeCivilizationAgainActivityID {
					return m.Context.Engine.JoyLifeCivilizationEvent(r, op, values["activityId"], values["missionId"], values["x"], values["y"], option)
				}
				return m.Context.Engine.JoyLifeEventCommand(r, op, values["activityId"], values["missionId"], values["x"], values["y"], option)
			})
		})
	}
}
