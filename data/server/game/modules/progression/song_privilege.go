package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongPrivilege(reg *message.Registry) {
	for _, op := range []string{"tryLimitPrivilege", "assistantAutoInvest"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "song privilege/investment takes no fields")}, nil
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if op == "tryLimitPrivilege" {
					return map[string]any{}, m.Context.Engine.TrySongPrivilege(r)
				}
				return m.Context.Engine.SongAssistantInvest(r)
			})
		})
	}
}
