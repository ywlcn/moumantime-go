package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerSixCampPeakGuess(reg *message.Registry, world string) {
	for _, op := range []string{"getGuessData", "guessSelect", "getGuessReward", "playerGuessDetail"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "guessSelect" {
				fields = append(fields, "unionIdArr")
			}
			if op == "playerGuessDetail" {
				fields = append(fields, "param")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak prediction fields")}, nil
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != 815 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak prediction activity")}, nil
			}
			args := gameconfig.Row{"activityId": id}
			if op == "guessSelect" {
				arr, ok := obj["unionIdArr"].([]any)
				if !ok || len(arr) != 3 {
					return message.Result{Response: proto.Refuse(q.Sequence, "three peak guilds required")}, nil
				}
				normalized := []any{}
				for _, raw := range arr {
					n, ok := message.Integer(raw)
					if !ok || n <= 0 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak guild")}, nil
					}
					normalized = append(normalized, n)
				}
				args["unionIdArr"] = normalized
			}
			if op == "playerGuessDetail" {
				n, ok := message.Integer(obj["param"])
				if !ok || n < 1 || n > 3 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak prediction tier")}, nil
				}
				args["param"] = n
			}
			return m.sixCampPeakBattleRequest(world, s, q, op, args)
		})
	}
}
