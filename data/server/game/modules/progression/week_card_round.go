package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWeekCardRound(reg *message.Registry) {
	reg.Register("weekCard", "weekCardRoundReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		var detail any
		out, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, er := message.Object(q.Data)
			if er != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid weekly reward request")
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok {
				return nil, gameplay.Deny("invalid weekly activity ID")
			}
			result, er := m.Context.Engine.ClaimWeekCardRound(r, id)
			if er != nil {
				return nil, er
			}
			detail, er = m.Context.Engine.GenericActivityDetail(r, id)
			return result, er
		})
		if err == nil && out.Response.Code == nil && detail != nil {
			out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}})
			out.Pushes = appendActivityPlayerData(out.Pushes, detail)
		}
		return out, err
	})
}
