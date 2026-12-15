package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) registerWarPersonalCallback(reg *message.Registry, world string) {
	reg.Register("warGrab", "callBack", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "fightType", "soldierType")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid personal callback")}, nil
		}
		if err != nil {
			return bad()
		}
		kind, ok := message.Integer(obj["soldierType"])
		if !ok || kind < 1 || kind > 4 {
			return bad()
		}
		typ, ok := message.Integer(obj["fightType"])
		if !ok || (typ != 202 && typ != 203 && typ != 3 && typ != 2 && typ != 4) {
			return bad()
		}
		return m.warMassMutate(s, q, world, "personal-callback", gameconfig.Row{"soldierType": kind, "fightType": typ})
	})
}
