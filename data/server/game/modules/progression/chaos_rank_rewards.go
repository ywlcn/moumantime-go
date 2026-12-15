package progression

import (
	"shiguang/game/message"
	"shiguang/proto"
)

func chaosRankRewardRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 818
}

func (m *Module) chaosRankReward(s *message.Session, q proto.Request, op string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos rank request")}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
		return bad()
	}
	field := "rankType"
	if op == "getRankReward" {
		field = "rankTid"
	}
	tid, ok := message.Integer(obj[field])
	if !ok || tid < 2210 || tid > 2212 {
		return bad()
	}
	for k, v := range obj {
		if k == "activityId" || k == field {
			continue
		}
		if k == "bigRankType" || k == "param" {
			n, valid := message.Integer(v)
			if v == nil || valid && (n == 0 || k == "bigRankType" && n == 270) {
				continue
			}
		}
		return bad()
	}
	return m.chaosFinalRankRequest(s, q, unionAccount, tid, 0, false, op)
}
