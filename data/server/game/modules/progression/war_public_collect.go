package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarPublicCollect(reg *message.Registry, world string) {
	reg.Register("warGrab", "getCollectInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "id")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid collect lookup")}, nil
		}
		if err != nil {
			return bad()
		}
		id, ok := message.Integer(obj["id"])
		if !ok || id <= 0 || id > 9007199254740991 {
			return bad()
		}
		return m.warMassMutate(s, q, world, "collect-info", gameconfig.Row{"id": id})
	})
}
