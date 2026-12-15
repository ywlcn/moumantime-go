package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) sixCampPeakKingReward(s *message.Session, q proto.Request, world, op string) (message.Result, error) {
	field := "rankType"
	if op == "getRankReward" {
		field = "rankTid"
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak title reward")}, nil
	}
	for k := range obj {
		if k != "activityId" && k != field && k != "param" {
			return message.Result{Response: proto.Refuse(q.Sequence, "unexpected peak title rank field")}, nil
		}
	}
	id, ok := message.Integer(obj["activityId"])
	tid, valid := message.Integer(obj[field])
	if !ok || !valid || id != 815 || (tid != 1501 && tid != 1 && tid != 2) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak title rank")}, nil
	}
	if x, exists := obj["param"]; exists && x != nil && x != "" && x != "0" {
		n, good := message.Integer(x)
		if !good || n != 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak title partition")}, nil
		}
	}
	internal := "peakKingClaim"
	if op == "rankState" {
		internal = "peakKingRankState"
	}
	if tid != 1501 {
		internal = "peakRankClaim"
		if op == "rankState" {
			internal = "peakRankState"
		}
	}
	res, err := m.sixCampPeakBattleRequest(world, s, q, internal, gameconfig.Row{"activityId": 815, "rankType": tid})
	if err == nil && res.Response.Code == nil {
		m.Context.MarkChanged(s.Account)
		if op == "getRankReward" {
			res.Response.Data = res.Response.Data.(map[string]any)["awardData"]
		}
	}
	return res, err
}
