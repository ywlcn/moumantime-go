package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolMilestones(reg *message.Registry) {
	for _, op := range []string{"activeLimit", "missionFight", "gainAchieveAward", "gainAllAchieveAward"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				var err error
				if q.Data != nil {
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid school milestone request")
					}
				}
				switch op {
				case "activeLimit":
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected trial arguments")
					}
					return map[string]any{}, m.Context.Engine.SchoolActiveLimit(r)
				case "gainAllAchieveAward":
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected achievement arguments")
					}
					return m.Context.Engine.SchoolGainAchieve(r, 0, true)
				case "gainAchieveAward":
					id, ok := message.Integer(obj["tid"])
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid school officer arguments")
					}
					_, err := m.Context.Engine.SchoolGainAchieve(r, id, false)
					return map[string]any{}, err
				case "missionFight":
					raw, ok := obj["tidList"].([]any)
					if !ok {
						if typed, valid := obj["tidList"].([]int64); valid {
							raw = make([]any, len(typed))
							for i, v := range typed {
								raw[i] = v
							}
							ok = true
						}
					}
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid school debate roster")
					}
					ids := make([]int64, len(raw))
					for i, v := range raw {
						n, valid := message.Integer(v)
						if !valid {
							return nil, gameplay.Deny("invalid school debate giant")
						}
						ids[i] = n
					}
					return m.Context.Engine.SchoolMissionFight(r, ids)
				}
				return nil, gameplay.Deny("unknown school milestone")
			})
		})
	}
}
