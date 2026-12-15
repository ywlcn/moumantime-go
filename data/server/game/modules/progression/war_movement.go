package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarMovement(reg *message.Registry, world string) {
	for _, op := range []string{"homeDefend", "defend", "recallTeam"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"soldierType", "count"}
			if op == "defend" {
				fields = []string{"soldierType", "pathList"}
			}
			if op == "recallTeam" {
				fields = []string{"tid"}
			}
			obj, err := egyptRequest(q, fields...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid war movement request")}, nil
			}
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				v, exists := obj[k]
				if !exists {
					return bad()
				}
				if k == "pathList" {
					ids, er := integers(v)
					if er != nil || len(ids) == 0 || len(ids) > 200 {
						return bad()
					}
					list := []any{}
					for _, id := range ids {
						if id <= 0 {
							return bad()
						}
						list = append(list, id)
					}
					args[k] = list
				} else {
					n, ok := message.Integer(v)
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad()
					}
					args[k] = n
				}
			}
			return m.warMassMutate(s, q, world, op, args)
		})
	}
}
