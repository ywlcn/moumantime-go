package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolButler(reg *message.Registry) {
	for _, op := range []string{"butlerAutoUpgradeBuildings", "butlerMissionAutoFight", "butlerSchoolStarAuto"} {
		reg.Register("school", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if q.Data != nil {
					obj, err := message.Object(q.Data)
					if err != nil || len(obj) > 0 {
						return nil, gameplay.Deny("unexpected school assistant arguments")
					}
				}
				switch op {
				case "butlerAutoUpgradeBuildings":
					return m.Context.Engine.SchoolButlerBuildings(r)
				case "butlerMissionAutoFight":
					return m.Context.Engine.SchoolButlerMissions(r)
				case "butlerSchoolStarAuto":
					return m.Context.Engine.SchoolButlerStars(r)
				}
				return nil, gameplay.Deny("unknown school assistant operation")
			})
		})
	}
}
