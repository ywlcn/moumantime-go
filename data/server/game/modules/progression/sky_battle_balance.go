package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleBalance(reg *message.Registry) {
	reg.Register("skyBattle", "balance", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky balance request")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky balance activity")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if id != gameplay.SkyBattleActivityID {
				return nil, gameplay.Deny("invalid sky balance activity")
			}
			return m.Context.Engine.SkyBattleBalance(r, id)
		})
	})
}
