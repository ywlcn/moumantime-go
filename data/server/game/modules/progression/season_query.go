package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSeasonQuery(reg *message.Registry) {
	reg.Register("seasonActivity", "enter", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, er := egyptRequest(q, "activityId")
		if er != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid season request")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid season id")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SeasonQueryEnter(r, id) })
	})
}
