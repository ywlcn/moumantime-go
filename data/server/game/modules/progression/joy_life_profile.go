package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeProfile(reg *message.Registry) {
	reg.Register("joyLife", "getOtherUserInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId", "userId", "serverId")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life profile request")}, nil
		}
		aid, a := message.Integer(obj["activityId"])
		id, b := message.Integer(obj["userId"])
		server, c := message.Integer(obj["serverId"])
		if !a || !b || !c || (aid != gameplay.JoyLifeActivityID && aid != gameplay.JoyLifeCivilizationActivityID) || id <= 0 || server <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life profile target")}, nil
		}
		roles, err := m.Context.Store.RolesByID([]int64{s.RoleID, id})
		if err != nil {
			return message.Result{}, err
		}
		actor, target := roles[s.RoleID], roles[id]
		if actor == nil || actor.Account != s.Account || !publicServerMatches(target, server) {
			return message.Result{Response: proto.Refuse(q.Sequence, "joy life profile unavailable")}, nil
		}
		var out any
		if aid == gameplay.JoyLifeCivilizationActivityID {
			out, err = m.Context.Engine.JoyLifeCivilizationOtherUserInfo(actor, target, aid)
		} else {
			out, err = m.Context.Engine.JoyLifeOtherUserInfo(actor, target, aid)
		}
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
