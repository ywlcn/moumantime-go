package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerRecharge(reg *message.Registry) {
	reg.Register("recharge", "tongBaoRecharge", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		activityID, aok := message.Integer(obj["activityId"])
		mallID, mok := message.Integer(obj["mallId"])
		if err != nil || len(obj) != 2 || !aok || !mok || activityID < 0 || mallID <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid recharge request")}, nil
		}
		nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return message.Result{Response: proto.Refuse(q.Sequence, "stale recharge request")}, nil
		}
		var detail any
		result, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			out, er := m.Context.Engine.TongBaoRecharge(r, activityID, mallID, nonce, q.Sequence)
			if er == nil && activityID > 0 {
				if activityID == gameplay.FirstRechargeActivityID {
					detail, er = m.Context.Engine.FirstRechargeDetail(r)
				} else {
					detail, er = m.Context.Engine.GenericActivityDetail(r, activityID)
				}
			}
			return out, er
		})
		if err == nil && result.Response.Code == nil {
			// Native UI watches 4015, shows the award and clears it locally.
			// Send it transiently: persisting it would replay the popup at login.
			result.Response.Changed = append(result.Response.Changed, int64(4015), result.Response.Data)
			if detail != nil {
				result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}})
				result.Pushes = appendActivityPlayerData(result.Pushes, detail)
			}
		}
		return result, err
	})
}
