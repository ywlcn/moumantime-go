package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerHorse(reg *message.Registry) {
	m.registerHorseRooms(reg)
	groups := map[string][]string{"horseRace": {"startGuide", "match", "confirm", "getReward", "getLevelReward", "enter", "cancelMatch"}, "horseCommon": {"selectHorse", "aiSelectHorse", "startRound", "getAllGameInfo", "getSelectHorseInfo", "getRanking", "endRaceGame", "AiReleaseSkill", "releaseSkill"}, "horseActivity": {"enter", "beginMatch", "confirm", "getMatchReward", "useVipRefresh"}}
	for module, ops := range groups {
		for _, op := range ops {
			op := op
			reg.Register(module, op, func(s *message.Session, q proto.Request) (message.Result, error) {
				m.horseMu.Lock()
				defer m.horseMu.Unlock()
				if op == "match" || op == "startGuide" || op == "beginMatch" {
					if err := m.horseSoloAvailable(s); err != nil {
						if gameplay.IsRefusal(err) {
							return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
						}
						return message.Result{}, err
					}
				}
				if op == "enter" && module == "horseRace" {
					return m.horseRoomRequest(s, q, op, map[string]int64{})
				}
				if obj, ok := q.Data.(map[string]any); ok {
					if id, valid := message.Integer(obj["matchId"]); valid && id >= 1000000000000 {
						args := map[string]int64{}
						for key, value := range obj {
							n, ok := message.Integer(value)
							if !ok {
								return message.Result{Response: proto.Refuse(q.Sequence, "invalid room race argument")}, nil
							}
							args[key] = n
						}
						return m.horseRoomRequest(s, q, op, args)
					}
				}
				var pushes []gameplay.HorsePush
				res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
					args := map[string]int64{}
					if q.Data != nil {
						obj, err := message.Object(q.Data)
						if err != nil {
							return nil, gameplay.Deny("invalid horse request")
						}
						for key, value := range obj {
							n, ok := message.Integer(value)
							if !ok {
								return nil, gameplay.Deny("invalid horse argument")
							}
							args[key] = n
						}
					}
					var data any
					var p []gameplay.HorsePush
					var err error
					if module == "horseActivity" {
						data, p, err = m.Context.Engine.HorseActivity(r, op, args)
					} else {
						data, p, err = m.Context.Engine.HorseCommand(r, op, args)
					}
					pushes = p
					return data, err
				})
				if err == nil && res.Response.Code == nil {
					for _, p := range pushes {
						res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: int(p.Code), Data: p.Data})
					}
				}
				return res, err
			})
		}
	}
}
