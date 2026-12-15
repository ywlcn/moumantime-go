package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongFollow(reg *message.Registry) {
	reg.Register("songDynasty", "setFollowPet", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid song pet fields")}, nil
		}
		pos, a := message.Integer(obj["pos"])
		pet, b := message.Integer(obj["pet"])
		if !a || !b || len(obj) != 2 || pos <= 0 || pos > 1000000 || pet < 0 || pet > 1000000 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid song pet fields")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return map[string]any{}, m.Context.Engine.SongFollow(r, pos, pet) })
	})
}
