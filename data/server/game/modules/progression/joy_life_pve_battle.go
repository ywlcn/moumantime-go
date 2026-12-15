package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeBattle(reg *message.Registry) {
	for _, op := range []string{"battleNpcSelect", "battleOpenSkill"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) < 2 || len(obj) > 3 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life battle request")}, nil
			}
			for k := range obj {
				if k != "activityId" && k != "battleNum" && k != "id" {
					return message.Result{Response: proto.Refuse(q.Sequence, "unknown battle argument")}, nil
				}
			}
			aid, ok := message.Integer(obj["activityId"])
			num, ok2 := message.Integer(obj["battleNum"])
			id := int64(0)
			if v, exists := obj["id"]; exists && v != nil {
				var valid bool
				id, valid = message.Integer(v)
				ok = ok && valid
			}
			if !ok || !ok2 || num <= 0 || id < 0 || op == "battleNpcSelect" && id <= 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid battle arguments")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID {
					return nil, gameplay.Deny("joy life role ownership mismatch")
				}
				if aid == gameplay.JoyLifeCivilizationActivityID || aid == gameplay.JoyLifeCivilizationAgainActivityID {
					return m.Context.Engine.JoyLifeCivilizationBattleBranch(r, op, aid, num, id)
				}
				return m.Context.Engine.JoyLifeBattleBranch(r, op, aid, num, id)
			})
		})
	}
}
