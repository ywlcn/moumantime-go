package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifePVE(reg *message.Registry) {
	for _, op := range []string{"enterPracticeMenu", "leavePracticeMenu", "missionEnterFloor", "exploreGrid"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "missionEnterFloor" || op == "exploreGrid" {
				fields = append(fields, "missionId")
			}
			if op == "exploreGrid" {
				fields = append(fields, "x", "y")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life PVE request")}, nil
			}
			values := map[string]int64{}
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid PVE integer")}, nil
				}
				values[k] = n
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID {
					return nil, gameplay.Deny("joy life role ownership mismatch")
				}
				if (values["activityId"] == gameplay.JoyLifeCivilizationActivityID || values["activityId"] == gameplay.JoyLifeCivilizationAgainActivityID) && op != "exploreGrid" {
					return m.Context.Engine.JoyLifeCivilizationMapCommand(r, op, values["activityId"], values["missionId"])
				}
				if values["activityId"] == gameplay.JoyLifeCivilizationActivityID || values["activityId"] == gameplay.JoyLifeCivilizationAgainActivityID {
					return m.Context.Engine.JoyLifeCivilizationExplore(r, values["activityId"], values["missionId"], values["x"], values["y"])
				}
				return m.Context.Engine.JoyLifePVECommand(r, op, values["activityId"], values["missionId"], values["x"], values["y"])
			})
		})
	}
}
