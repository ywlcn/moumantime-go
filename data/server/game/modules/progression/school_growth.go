package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolGrowth(reg *message.Registry) {
	for _, op := range []string{"unlock", "childLvUp", "childLvUpOneKey", "stepUp", "starUp", "appoint"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				var err error
				if q.Data != nil {
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid school growth request")
					}
				}
				if err = m.Context.Engine.SchoolGrowthSync(r); err != nil {
					return nil, err
				}
				switch op {
				case "starUp":
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected school star arguments")
					}
					err = m.Context.Engine.SchoolStarUp(r)
				case "appoint":
					if len(obj) < 1 || len(obj) > 2 {
						return nil, gameplay.Deny("invalid school appointment request")
					}
					giant, ok := message.Integer(obj["giantTid"])
					if !ok {
						return nil, gameplay.Deny("invalid school teacher id")
					}
					school := int64(0)
					if raw, exists := obj["schoolTid"]; exists {
						var valid bool
						school, valid = message.Integer(raw)
						if !valid || school < 0 {
							return nil, gameplay.Deny("invalid school appointment target")
						}
					}
					err = m.Context.Engine.SchoolAppoint(r, giant, school)
				default:
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid school growth arguments")
					}
					key := "tid"
					if op == "childLvUp" {
						key = "childTid"
					}
					id, ok := message.Integer(obj[key])
					if !ok {
						return nil, gameplay.Deny("invalid school growth id")
					}
					switch op {
					case "unlock":
						err = m.Context.Engine.SchoolUnlock(r, id)
					case "childLvUp":
						err = m.Context.Engine.SchoolChildUpgrade(r, id, false)
					case "childLvUpOneKey":
						err = m.Context.Engine.SchoolChildUpgrade(r, id, true)
					case "stepUp":
						err = m.Context.Engine.SchoolStepUp(r, id)
					}
				}
				return map[string]any{}, err
			})
		})
	}
}
