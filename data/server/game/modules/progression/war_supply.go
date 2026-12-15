package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarSupply(reg *message.Registry) {
	for _, pair := range [][2]string{{"war", "exchangeFood"}, {"warSupport", "produceAccelerate"}} {
		module, op := pair[0], pair[1]
		reg.Register(module, op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var value any = q.Data
			if op == "exchangeFood" {
				obj, err := egyptRequest(q, "count")
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid war exchange request")}, nil
				}
				value = obj["count"]
			}
			count, ok := message.Integer(value)
			if !ok || count < 1 || count > 9007199254740991 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid war supply count")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.WarSupply(r, op, count) })
		})
	}
}
