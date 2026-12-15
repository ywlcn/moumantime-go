package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongDevelopment(reg *message.Registry) {
	m.registerSongRank(reg)
	m.registerSongTrade(reg)
	m.registerSongTravel(reg)
	m.registerSongTasks(reg)
	m.registerSongFollow(reg)
	m.registerSongAutoConfig(reg)
	m.registerSongRewards(reg)
	m.registerSongPrivilege(reg)
	m.registerSongAutoRun(reg)
	for _, op := range []string{"unlockArea", "upgradeArea", "upgradeTitle", "invest", "upgradeCar", "upgradeCarPart", "repairCar"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid song arguments")}, nil
				}
			}
			fields := []string{}
			switch op {
			case "unlockArea", "upgradeArea", "upgradeCarPart":
				fields = []string{"tid"}
			case "invest":
				fields = []string{"tid", "value"}
			case "repairCar":
				fields = []string{"count"}
			}
			if len(obj) != len(fields) {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected song fields")}, nil
			}
			args := gameconfig.Row{}
			for _, field := range fields {
				n, ok := message.Integer(obj[field])
				if op == "repairCar" && field == "count" {
					n, ok = songRepairCount(obj[field])
				}
				if !ok || n < 1 || n > 9007199254740991 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid song integer")}, nil
				}
				args[field] = n
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SongDevelopment(r, op, args) })
		})
	}
}
