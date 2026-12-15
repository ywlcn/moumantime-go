package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFairyRabbit(reg *message.Registry) {
	for _, op := range []string{"enter", "draw", "drawAll", "selectBigReward"} {
		reg.Register("fairyRabbit", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			expected := 1
			if op == "selectBigReward" {
				expected = 4
			}
			args := map[string]int64{}
			valid := err == nil && len(obj) == expected
			for k, v := range obj {
				n, ok := message.Integer(v)
				valid = valid && ok && (k == "activityId" || op == "selectBigReward" && (k == "floor" || k == "index" || k == "id"))
				args[k] = n
			}
			valid = valid && args["activityId"] == 846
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
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "fairyRabbit."+op, obj, func(actor *storage.Role) (any, error) { return m.Context.Engine.FairyRabbit(actor, op, args) })
			})
		})
	}
}
