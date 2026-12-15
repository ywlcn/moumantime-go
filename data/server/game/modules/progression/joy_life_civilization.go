package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeCivilization(reg *message.Registry) {
	reg.Register("joyLife", "buildLevelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		build, ok := message.Integer(q.Data)
		if !ok || build < 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid civilization building")}, nil
		}
		var change map[string]any
		out, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if r.ID != s.RoleID {
				return nil, gameplay.Deny("civilization ownership mismatch")
			}
			var er error
			change, er = m.Context.Engine.JoyLifeCivilizationBuild(r, build)
			return map[string]any{}, er
		})
		if err == nil && out.Response.Code == nil {
			out.BeforeResponse = append(out.BeforeResponse, proto.Push{Sequence: -3, OpCode: 214178, Data: map[string]any{"changeData": change}})
		}
		return out, err
	})
}
