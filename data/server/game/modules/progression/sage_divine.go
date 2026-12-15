package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSageDivine(reg *message.Registry) {
	for _, op := range []string{"happen", "divine"} {
		reg.Register("sageDivine", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			key := "combo"
			if op == "divine" {
				key = "eventIndex"
			}
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sage divination fields")}, nil
			}
			n, ok := message.Integer(obj[key])
			if !ok {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sage divination value")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SageDivine(r, op, n) })
		})
	}
}
