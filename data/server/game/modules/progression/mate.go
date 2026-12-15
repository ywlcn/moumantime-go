package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMate(reg *message.Registry) {
	for _, op := range []string{"releaseRecord", "unlock", "unlockByItem", "giveGift", "upgradeSkin", "setSkin", "upgradeLove", "loveGiant", "upgradeArt"} {
		op := op
		reg.Register("mate", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				id, arg, count := int64(0), int64(0), int64(0)
				if op == "releaseRecord" {
					return m.Context.Engine.Mate(r, op, 0, 0, 0)
				}
				if op == "upgradeLove" {
					var ok bool
					id, ok = message.Integer(q.Data)
					if !ok {
						return nil, gameplay.Deny("invalid mate ID")
					}
				} else {
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid mate request")
					}
					key := "tid"
					if op == "loveGiant" {
						key = "mate"
					}
					var ok bool
					id, ok = message.Integer(v[key])
					if !ok {
						return nil, gameplay.Deny("invalid mate ID")
					}
					key = map[string]string{"unlockByItem": "item", "giveGift": "giftItem", "loveGiant": "giant", "upgradeArt": "artIdx"}[op]
					if key != "" {
						arg, ok = message.Integer(v[key])
						if !ok {
							return nil, gameplay.Deny("invalid mate argument")
						}
					}
					if op == "giveGift" {
						count, ok = message.Integer(v["count"])
						if !ok {
							return nil, gameplay.Deny("invalid gift count")
						}
					}
				}
				return m.Context.Engine.Mate(r, op, id, arg, count)
			})
		})
	}
}
