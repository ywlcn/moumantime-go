package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongRewards(reg *message.Registry) {
	reg.Register("songDynasty", "getAdAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "song ad award takes no fields")}, nil
			}
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SongAdAward(r) })
	})
}
