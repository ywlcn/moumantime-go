package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolBooks(reg *message.Registry) {
	for _, op := range []string{"bookUnlock", "readBook", "readAllBook"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				switch op {
				case "bookUnlock":
					id, ok := message.Integer(q.Data)
					if !ok {
						return nil, gameplay.Deny("invalid school book id")
					}
					return map[string]any{}, m.Context.Engine.UnlockSchoolBook(r, id)
				case "readBook":
					v, err := message.Object(q.Data)
					if err != nil || len(v) != 2 {
						return nil, gameplay.Deny("invalid school reading arguments")
					}
					id, ok := message.Integer(v["bookTid"])
					n, valid := message.Integer(v["count"])
					if !ok || !valid {
						return nil, gameplay.Deny("invalid school reading arguments")
					}
					return m.Context.Engine.ReadSchoolBooks(r, id, n, false)
				default:
					if q.Data != nil {
						v, err := message.Object(q.Data)
						if err != nil || len(v) != 0 {
							return nil, gameplay.Deny("unexpected school reading arguments")
						}
					}
					return m.Context.Engine.ReadSchoolBooks(r, 0, 0, true)
				}
			})
		})
	}
}
