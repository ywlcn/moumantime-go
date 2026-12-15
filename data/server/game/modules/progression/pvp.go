package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPVP(reg *message.Registry) {
	for _, op := range []string{"getMatchList", "match", "fight", "getRecords", "getStageRank"} {
		op := op
		reg.Register("pvp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if gameplay.Get(r, gameplay.Key(2004, 902)) == 0 {
					return nil, gameplay.Deny("pvp locked")
				}
				switch op {
				case "getMatchList", "match":
					return e.PVPMatches(r, op == "match")
				case "getRecords":
					return e.PVPRecords(r)
				case "fight":
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid pvp request")
					}
					id, ok := message.Integer(v["targetId"])
					if !ok {
						return nil, gameplay.Deny("invalid pvp target")
					}
					return e.PVPFight(r, id)
				case "getStageRank":
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid rank request")
					}
					stage, a := message.Integer(v["stage"])
					count, b := message.Integer(v["count"])
					if !a || !b || count < 1 || count > 100 || stage != gameplay.Get(r, 16064) {
						return nil, gameplay.Deny("invalid local rank scope")
					}
					return map[string]any{"list": []any{map[string]any{"roleId": r.ID, "rank": 1, "value": gameplay.Get(r, 1064)}}, "myRank": 1, "myValue": gameplay.Get(r, 1064), "stageChange": 0}, nil
				}
				return nil, gameplay.Deny("unknown pvp operation")
			})
		})
	}
}
