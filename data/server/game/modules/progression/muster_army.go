package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMusterArmy(reg *message.Registry) {
	for _, op := range []string{"enter", "toggle", "tips", "kill", "claim", "draw", "drawoptional"} {
		reg.Register("musterArmy", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			args := map[string]int64{}
			choices := map[int64]int64{}
			id, ok := message.Integer(obj["activityId"])
			valid := err == nil && ok && id == 843
			fields := []string{}
			switch op {
			case "toggle":
				fields = []string{"type"}
			case "draw":
				fields = []string{"count"}
			case "kill":
				fields = []string{"fromx", "fromy", "tox", "toy"}
			}
			expected := 1 + len(fields)
			if op == "kill" {
				expected++
				boom, ok := obj["boom"].(bool)
				valid = valid && ok
				if boom {
					args["boom"] = 1
				}
			}
			if op == "drawoptional" {
				expected++
				items, ok := obj["params"].([]any)
				valid = valid && ok && len(items) > 0 && len(items) <= 10
				for _, raw := range items {
					row, er := message.Object(raw)
					item, ok := message.Integer(row["id"])
					valid = valid && er == nil && ok && len(row) == 2
					index, ok := message.Integer(row["index"])
					_, duplicate := choices[item]
					valid = valid && ok && !duplicate
					choices[item] = index
				}
			}
			valid = valid && len(obj) == expected
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				valid = valid && ok
				args[k] = n
			}
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid muster request")}, nil
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired muster request")}, nil
			}
			res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "musterArmy."+op, obj, func(actor *storage.Role) (any, error) {
					data, er := m.Context.Engine.MusterArmy(actor, op, args, choices)
					if er != nil {
						return nil, er
					}
					state, er := m.Context.Engine.MusterArmySnapshot(actor)
					return map[string]any{"reply": data, "state": state}, er
				})
			})
			if err == nil && res.Response.Code == nil {
				wrapper, ok := res.Response.Data.(map[string]any)
				if ok {
					res.Response.Data = wrapper["reply"]
					res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 2060001, Data: wrapper["state"]})
				}
			}
			return res, err
		})
	}
}
