package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTangMarketTasks(reg *message.Registry) {
	for _, op := range []string{"setTaskFull", "getTaskAward", "getAllTaskAward", "getTaskStageAward"} {
		reg.Register("tangMarket", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid tang task fields")}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return refuse()
				}
			}
			var id int64
			if op == "getAllTaskAward" {
				if len(obj) != 0 {
					return refuse()
				}
			} else {
				var ok bool
				id, ok = message.Integer(obj["tid"])
				if !ok || id <= 0 || len(obj) != 1 {
					return refuse()
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.TangMarketTasks(r, op, id) })
		})
	}
}
