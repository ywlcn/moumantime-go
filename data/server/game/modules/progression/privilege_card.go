package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPrivilegeCards(reg *message.Registry) {
	reg.Register("privilegeCard", "getAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid card reward request")
			}
			kind, ok := message.Integer(obj["type"])
			if !ok {
				return nil, gameplay.Deny("invalid card type")
			}
			return m.Context.Engine.ClaimPrivilegeCard(r, kind)
		})
	})
}
