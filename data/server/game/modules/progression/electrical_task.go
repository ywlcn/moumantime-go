package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerElectricalTasks(reg *message.Registry) {
	reg.Register("leader", "electricalTaskFinish", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("invalid electrical task request")
				}
			}
			return map[string]any{}, m.Context.Engine.FinishElectricalTask(r)
		})
	})
	reg.Register("leader", "electricalTaskGainAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid electrical reward request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid electrical stage")
			}
			return m.Context.Engine.ClaimElectricalTask(r, id)
		})
	})
}
