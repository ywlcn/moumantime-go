package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerGiantResonance(reg *message.Registry) {
	for _, op := range []string{"getGiantStarExp", "batchGetGiantStarExp", "getLevelReward"} {
		reg.Register("giantResonance", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				var err error
				if q.Data != nil {
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid resonance request")
					}
				}
				if op == "getLevelReward" {
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected resonance reward arguments")
					}
					return m.Context.Engine.ClaimResonanceLevel(r)
				}
				if len(obj) != 1 {
					return nil, gameplay.Deny("invalid resonance selection")
				}
				var ids []int64
				if op == "getGiantStarExp" {
					id, ok := message.Integer(obj["tid"])
					if !ok {
						return nil, gameplay.Deny("invalid resonance giant")
					}
					ids = []int64{id}
				} else {
					ids, err = integers(obj["tidList"])
					if err != nil {
						return nil, err
					}
				}
				return map[string]any{}, m.Context.Engine.ClaimGiantResonance(r, ids)
			})
		})
	}
}
