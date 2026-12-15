package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBowl(reg *message.Registry) {
	reg.Register("treasureBowl", "getPlayerInviteCode", func(s *message.Session, q proto.Request) (message.Result, error) {
		code, err := m.Context.Store.PlayerInviteCode(s.Account)
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"inviteCode": code}}}, nil
	})
	for _, op := range []string{"draw", "notice", "ShareGame", "getAwardLeftInfo"} {
		op := op
		reg.Register("wealthAccumulator", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid bowl request")
				}
				id, ok := message.Integer(obj["activityId"])
				if !ok {
					return nil, gameplay.Deny("invalid activity ID")
				}
				var count int64
				if op == "draw" {
					count, ok = message.Integer(obj["drawNum"])
					if !ok {
						return nil, gameplay.Deny("invalid draw count")
					}
				}
				return m.Context.Engine.Bowl(r, op, id, count)
			})
		})
	}
}
