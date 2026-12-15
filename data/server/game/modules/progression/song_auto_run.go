package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSongAutoRun(reg *message.Registry) {
	for _, op := range []string{"setAutoRunning", "autoTick", "stopAutoRunning", "seeAutoResult", "assistantAutoRun"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid song automatic trading fields")}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return refuse()
				}
			}
			var line int64
			var mode bool
			var path []int64
			switch op {
			case "stopAutoRunning", "seeAutoResult":
				if len(obj) != 0 {
					return refuse()
				}
			case "autoTick":
				var ok bool
				path, ok = songAutoList(obj["pathList"], false)
				if !ok || len(obj) != 1 {
					return refuse()
				}
			default:
				var ok bool
				line, ok = message.Integer(obj["line"])
				if !ok || line < 0 || line > 1000000 {
					return refuse()
				}
				mode, ok = obj["autoMode"].(bool)
				if !ok {
					return refuse()
				}
				if op == "assistantAutoRun" {
					path, ok = songAutoList(obj["pathList"], false)
					if !ok || len(obj) != 3 {
						return refuse()
					}
				} else if len(obj) != 2 {
					return refuse()
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SongAutoRun(r, op, line, mode, path) })
		})
	}
}
