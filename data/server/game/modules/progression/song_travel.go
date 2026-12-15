package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongTravel(reg *message.Registry) {
	for _, op := range []string{"moveToCity", "speedUp", "arriveCity"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid song travel arguments")}, nil
				}
			}
			var path []int64
			var count int64
			valid := false
			switch op {
			case "moveToCity":
				raw, ok := obj["pathList"].([]any)
				valid = ok && len(obj) == 1 && len(raw) > 0 && len(raw) < 100
				if valid {
					for _, v := range raw {
						id, ok := message.Integer(v)
						if !ok || id <= 0 || id > 1000000 {
							valid = false
							break
						}
						path = append(path, id)
					}
				}
			case "speedUp":
				var ok bool
				count, ok = message.Integer(obj["count"])
				valid = ok && len(obj) == 1 && count > 0 && count <= 9007199254740991
			case "arriveCity":
				valid = len(obj) == 0
			}
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid song travel fields")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SongTravel(r, op, path, count) })
		})
	}
}
