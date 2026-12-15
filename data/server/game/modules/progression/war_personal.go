package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarPersonal(reg *message.Registry, world string) {
	for _, op := range []string{"dispatch", "eventSettle"} {
		reg.Register("warGrab", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"posTidList"}
			if op == "dispatch" {
				fields = []string{"soldierType", "id", "cityTid", "fightType", "pathList"}
			}
			obj, err := egyptRequest(q, fields...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid personal event request")}, nil
			}
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "pathList" || k == "posTidList" {
					ids, er := integers(v)
					if er != nil || len(ids) > 20 {
						return bad()
					}
					list := []any{}
					for _, id := range ids {
						if id <= 0 || id > 9007199254740991 {
							return bad()
						}
						list = append(list, id)
					}
					args[k] = list
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 {
						return bad()
					}
					args[k] = n
				}
			}
			command := "personal-settle"
			if op == "dispatch" {
				command = "personal-dispatch"
			}
			return m.warMassMutate(s, q, world, command, args)
		})
	}
}
