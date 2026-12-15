package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTeamPveRewards(reg *message.Registry) {
	for _, op := range []string{"taskRewardList", "reward", "gainStoreyAward", "boxRewardList", "boxReward"} {
		reg.Register("teamPve", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve reward fields")}, nil
				}
			}
			fields := []string{}
			if op == "reward" {
				fields = []string{"storey", "id"}
			}
			if op == "boxReward" {
				fields = []string{"tid"}
			}
			if len(obj) != len(fields) {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected team pve reward fields")}, nil
			}
			args := gameconfig.Row{}
			for _, field := range fields {
				n, ok := message.Integer(obj[field])
				if !ok || n < 1 || n > 9007199254740991 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve reward value")}, nil
				}
				args[field] = n
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.TeamPveRewardCommand(r, op, args) })
		})
	}
}
