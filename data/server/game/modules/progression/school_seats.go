package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSchoolSeats(reg *message.Registry) {
	reg.Register("school", "finishTask", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("unexpected school task arguments")
				}
			}
			return m.Context.Engine.FinishSchoolTasks(r)
		})
	})
	reg.Register("school", "setTaskFull", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("unexpected school task arguments")
				}
			}
			if gameplay.Get(r, gameplay.Key(2004, 3101)) == 0 {
				return nil, gameplay.Deny("school locked")
			}
			task := m.Context.Engine.Config.Get("SchoolTask", gameplay.Get(r, 10112))
			if task == nil {
				return nil, gameplay.Deny("no active school task")
			}
			if gameplay.Get(r, 12112) == 0 {
				if err := m.Context.Engine.Require(r, task["need_con"], gameplay.Get(r, 11112)); err != nil {
					return nil, err
				}
				r.Set(12112, 1)
			}
			return map[string]any{}, nil
		})
	})
	reg.Register("school", "seatUnlock", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid school seat request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid school seat id")
			}
			row := m.Context.Engine.Config.Get("SchoolSeat", id)
			if row == nil || gameplay.Get(r, gameplay.Key(2004, 3101)) == 0 || gameplay.Get(r, gameplay.Key(1112, row.N("school"))) == 0 {
				return nil, gameplay.Deny("school seat unavailable")
			}
			if err := m.Context.Engine.Require(r, row["unlock_con"], 0); err != nil {
				return nil, err
			}
			r.Set(gameplay.Key(4112, id), 1)
			return map[string]any{}, nil
		})
	})
}
