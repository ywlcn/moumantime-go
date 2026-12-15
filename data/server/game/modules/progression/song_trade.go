package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongTrade(reg *message.Registry) {
	for _, op := range []string{"buyGoods", "sellGoods"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid song market arguments")}, nil
			}
			lists := [2][]int64{}
			for i, field := range []string{"goods", "counts"} {
				raw, ok := obj[field].([]any)
				if !ok || len(raw) == 0 || len(raw) > 100 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid song market list")}, nil
				}
				for _, value := range raw {
					n, ok := message.Integer(value)
					if !ok || n < 1 || n > 1000000 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid song market integer")}, nil
					}
					lists[i] = append(lists[i], n)
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.SongTrade(r, op == "sellGoods", lists[0], lists[1])
			})
		})
	}
}
