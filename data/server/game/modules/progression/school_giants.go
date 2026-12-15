package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolGiants(reg *message.Registry) {
	for _, op := range []string{"giantLvUp", "giantStepUp", "giantLvUpOneKey", "giantLvUpAll"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				id := int64(0)
				if op == "giantLvUpAll" {
					if q.Data != nil {
						v, err := message.Object(q.Data)
						if err != nil || len(v) != 0 {
							return nil, gameplay.Deny("unexpected school upgrade arguments")
						}
					}
				} else {
					v, err := message.Object(q.Data)
					if err != nil || len(v) != 1 {
						return nil, gameplay.Deny("invalid school giant request")
					}
					var ok bool
					id, ok = message.Integer(v["tid"])
					if !ok {
						return nil, gameplay.Deny("invalid school giant id")
					}
				}
				return m.Context.Engine.DevelopSchoolGiant(r, op, id)
			})
		})
	}
}
