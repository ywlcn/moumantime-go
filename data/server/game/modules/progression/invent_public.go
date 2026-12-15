package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

func (m *Module) registerOtherInvent(reg *message.Registry) {
	reg.Register("other", "getOtherInventInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 2 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid invention profile query")}, nil
		}
		id, a := message.Integer(obj["roleId"])
		server, b := message.Integer(obj["serverId"])
		if !a || !b || id <= 0 || server <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid invention profile owner")}, nil
		}
		roles, err := m.Context.Store.RolesByID([]int64{id})
		if err != nil {
			return message.Result{}, err
		}
		target := roles[id]
		if !publicServerMatches(target, server) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invention profile unavailable")}, nil
		}
		data, err := m.Context.Engine.PublicInventInfo(target)
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
