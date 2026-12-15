package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerShop(reg *message.Registry) {
	for _, op := range []string{"buy", "batchBuy", "batchBuyNoUse"} {
		op := op
		reg.Register("shop", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				list, ok := q.Data.([]any)
				if op == "buy" {
					list, ok = []any{q.Data}, true
				}
				if !ok || len(list) == 0 || len(list) > 100 {
					return nil, gameplay.Deny("invalid shop list")
				}
				entries := make([]gameplay.ShopEntry, 0, len(list))
				for _, raw := range list {
					obj, err := message.Object(raw)
					if err != nil || len(obj) != 2 {
						return nil, gameplay.Deny("invalid shop entry")
					}
					id, idOK := message.Integer(obj["tid"])
					count, countOK := message.Integer(obj["count"])
					if !idOK || !countOK {
						return nil, gameplay.Deny("invalid shop integers")
					}
					entries = append(entries, gameplay.ShopEntry{ID: id, Count: count})
				}
				if op == "batchBuyNoUse" {
					return m.Context.Engine.ShopBuyNoUse(r, entries)
				}
				awards, err := m.Context.Engine.ShopBuy(r, entries)
				if err != nil {
					return nil, err
				}
				if op == "buy" {
					return awards[0], nil
				}
				return awards, nil
			})
		})
	}
}
