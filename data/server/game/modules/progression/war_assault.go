package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarAssault(reg *message.Registry, world string) {
	reg.Register("war", "dispatch", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid siege request")}, nil
		}
		obj, err := egyptRequest(q, "soldierType", "pathList")
		if err != nil {
			return bad()
		}
		kind, ok := message.Integer(obj["soldierType"])
		if !ok || kind <= 0 {
			return bad()
		}
		ids, err := integers(obj["pathList"])
		if err != nil || len(ids) < 2 || len(ids) > 200 {
			return bad()
		}
		path := []any{}
		for _, id := range ids {
			if id <= 0 || id > 9007199254740991 {
				return bad()
			}
			path = append(path, id)
		}
		return m.warMassMutate(s, q, world, "dispatch", gameconfig.Row{"soldierType": kind, "pathList": path})
	})
}
