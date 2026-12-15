package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLotteryWheel(reg *message.Registry) {
	for _, op := range []string{"draw", "setWish"} {
		reg.Register("lotteryWheel", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			expected := 2
			if op == "draw" {
				expected = 3
			}
			args := map[string]int64{}
			valid := err == nil && len(obj) == expected
			for k, v := range obj {
				n, ok := message.Integer(v)
				valid = valid && ok && (k == "activityId" || op == "draw" && (k == "times" || k == "drawItemType") || op == "setWish" && k == "wishIndex")
				args[k] = n
			}
			valid = valid && args["activityId"] == 849
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid lottery request")}, nil
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired lottery request")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "lotteryWheel."+op, obj, func(actor *storage.Role) (any, error) { return m.Context.Engine.LotteryWheel(actor, op, args) })
			})
		})
	}
}
