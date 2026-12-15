package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolSource(reg *message.Registry) {
	for _, op := range []string{"normalSummon", "autoSummon", "settle", "itemSettle", "gainAdAward", "watchAllAd"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				var err error
				if q.Data != nil {
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid school source request")
					}
				}
				if op == "itemSettle" {
					n, ok := message.Integer(obj["count"])
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid school card request")
					}
					return m.Context.Engine.SchoolItemSettle(r, n)
				}
				if len(obj) != 0 {
					return nil, gameplay.Deny("unexpected school source arguments")
				}
				switch op {
				case "normalSummon":
					err = m.Context.Engine.SchoolNormalSummon(r)
				case "autoSummon":
					err = m.Context.Engine.SchoolAutoSummon(r)
				case "settle":
					return m.Context.Engine.SchoolSettle(r)
				case "gainAdAward", "watchAllAd":
					return m.Context.Engine.SchoolAdAward(r, op == "watchAllAd")
				}
				return map[string]any{}, err
			})
		})
	}
}
