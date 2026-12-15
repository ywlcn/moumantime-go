package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerKyoto(reg *message.Registry) {
	for _, op := range []string{"enterActivity", "chooseReward", "shoot", "getReward", "reset"} {
		reg.Register("kyoto", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op != "enterActivity" {
				fields = append(fields, "area")
			}
			if op == "chooseReward" {
				fields = append(fields, "reward")
			}
			if op == "shoot" {
				fields = append(fields, "cnt")
			}
			obj, err := egyptRequest(q, fields...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid kyoto request")}, nil
			}
			if err != nil {
				return bad()
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != 845 {
				return bad()
			}
			area, cnt := int64(0), int64(0)
			reward := ""
			if op != "enterActivity" {
				area, ok = message.Integer(obj["area"])
				if !ok {
					return bad()
				}
			}
			if op == "shoot" {
				cnt, ok = message.Integer(obj["cnt"])
				if !ok {
					return bad()
				}
			}
			if op == "chooseReward" {
				reward, ok = obj["reward"].(string)
				if !ok {
					return bad()
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad()
			}
			res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if op == "enterActivity" || op == "getReward" {
					return m.Context.Engine.Kyoto(r, op, area, cnt, reward)
				}
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "kyoto."+op, obj, func(c *storage.Role) (any, error) { return m.Context.Engine.Kyoto(c, op, area, cnt, reward) })
			})
			if err == nil && res.Response.Code == nil {
				m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 217000, Data: &gameplay.KyotoPush{Account: s.Account}})
			}
			return res, err
		})
	}
}
