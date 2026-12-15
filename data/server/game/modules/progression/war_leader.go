package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarLeader(reg *message.Registry, world string) {
	reg.Register("warGrab", "fightLeader", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "soldierType", "pathList")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid leader fight")}, nil
		}
		if err != nil {
			return bad()
		}
		kind, ok := message.Integer(obj["soldierType"])
		if !ok || kind < 1 || kind > 4 {
			return bad()
		}
		ids, err := integers(obj["pathList"])
		if err != nil || len(ids) == 0 || len(ids) > 20 {
			return bad()
		}
		path := []any{}
		for _, id := range ids {
			if id <= 0 || id > 9007199254740991 {
				return bad()
			}
			path = append(path, id)
		}
		return m.warMassMutate(s, q, world, "personal-dispatch", gameconfig.Row{"soldierType": kind, "fightType": int64(2), "pathList": path})
	})
}
