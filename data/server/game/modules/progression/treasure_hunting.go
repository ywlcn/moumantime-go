package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTreasureHunting(reg *message.Registry) {
	for _, op := range []string{"fire", "pass", "custom"} {
		reg.Register("treasurehunting", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			expected := 1
			if op == "custom" {
				expected = 3
			}
			args := map[string]int64{}
			valid := err == nil && len(obj) == expected
			for k, v := range obj {
				n, ok := message.Integer(v)
				valid = valid && ok && (k == "activity" || op == "custom" && (k == "stage" || k == "index"))
				args[k] = n
			}
			valid = valid && args["activity"] == 848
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

			res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "treasurehunting."+op, obj, func(actor *storage.Role) (any, error) {
					data, er := m.Context.Engine.TreasureHunting(actor, op, args)
					if er != nil {
						return nil, er
					}
					state, er := m.Context.Engine.TreasureHuntingSnapshot(actor)
					return map[string]any{"reply": data, "state": state}, er
				})
			})
			if err == nil && res.Response.Code == nil {
				wrapper, ok := res.Response.Data.(map[string]any)
				if ok {
					res.Response.Data = wrapper["reply"]
					res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 2080001, Data: wrapper["state"]})
				}
			}
			return res, err
		})
	}
}
