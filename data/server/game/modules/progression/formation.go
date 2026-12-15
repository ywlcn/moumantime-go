package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFormation(reg *message.Registry) {
	reg.Register("formation", "toggle", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil || len(v) != 1 {
				return nil, gameplay.Deny("invalid formation request")
			}
			index, ok := message.Integer(v["index"])
			if !ok {
				return nil, gameplay.Deny("invalid formation index")
			}
			return map[string]any{}, m.Context.Engine.ToggleFormation(r, index)
		})
	})
	reg.Register("formation", "setPetPloy", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil || len(v) != 4 {
				return nil, gameplay.Deny("invalid recommendation request")
			}
			lists := make([][]int64, 4)
			for i, key := range []string{"petTid", "petSlot", "ployTid", "ployLevel"} {
				lists[i], err = integers(v[key])
				if err != nil {
					return nil, err
				}
			}
			return map[string]any{}, m.Context.Engine.SetFormationPetPloy(r, lists[0], lists[1], lists[2], lists[3])
		})
	})
}
