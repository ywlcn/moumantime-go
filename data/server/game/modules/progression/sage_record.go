package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSageRecord(reg *message.Registry) {
	for _, op := range []string{"getGainTitleInfos", "getGainTitleInfo", "getSageRecord", "getSageRoleRecord", "dailyLike", "newLike", "titleRewardReceive", "gainHonorAchieve"} {
		reg.Register("sageRecord", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sage record arguments")}, nil
			}
			obj, err := message.Object(q.Data)
			if q.Data == nil {
				obj = map[string]any{}
				err = nil
			}
			if err != nil {
				return bad()
			}
			var tid, count int64
			var params []int64
			switch op {
			case "getGainTitleInfos", "dailyLike":
				if len(obj) != 0 {
					return bad()
				}
			case "getSageRoleRecord":
				if len(obj) != 1 {
					return bad()
				}
				list, ok := obj["params"].([]any)
				if !ok || len(list) > 200 {
					return bad()
				}
				for _, v := range list {
					n, ok := message.Integer(v)
					if !ok || n < 1 || n > 100000 {
						return bad()
					}
					params = append(params, n)
				}
			default:
				n, ok := message.Integer(obj["tid"])
				if !ok || n < 1 || n > 100000 {
					return bad()
				}
				tid = n
				if op == "getSageRecord" {
					n, ok = message.Integer(obj["count"])
					if !ok || n < 1 || n > 10000 || len(obj) != 2 {
						return bad()
					}
					count = n
				} else if len(obj) != 1 {
					return bad()
				}
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			server := gameplay.Get(actor, 1061)
			actual, err := m.Context.Store.SageRankingParticipants(server, m.Context.Engine.SageRankingProjection())
			if err != nil {
				return message.Result{}, err
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if gameplay.Get(r, 1061) != server {
					return nil, gameplay.Deny("sage server changed; retry")
				}
				return m.Context.Engine.SageRecords(r, actual, op, tid, count, params)
			})
		})
	}
}
