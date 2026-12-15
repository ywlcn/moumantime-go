package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) registerMarketActions(reg *message.Registry) {
	reg.Register("market", "getRumorReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.MarketRumorReward(r) })
	})
	for _, op := range []string{"guideAddGoods", "guideSettle"} {
		op := op
		reg.Register("market", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.MarketGuide(r, op == "guideSettle")
			})
		})
	}
	for _, op := range []string{"unlockCustomer", "addGoodsOneKey", "saveUnselected"} {
		op := op
		reg.Register("market", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid market request")
				}
				if op == "unlockCustomer" {
					id, ok := message.Integer(obj["tid"])
					if !ok {
						return nil, gameplay.Deny("invalid customer")
					}
					return map[string]any{}, m.Context.Engine.MarketCustomer(r, id)
				}
				assistant, valid := obj["fromAssistant"].(bool)
				if !valid || assistant {
					return nil, gameplay.Deny("assistant market action unavailable")
				}
				values, err := message.Object(obj["dataMap"])
				if err != nil {
					return nil, gameplay.Deny("invalid market selection")
				}
				excluded := map[int64]bool{}
				for key, raw := range values {
					id, err := strconv.ParseInt(key, 10, 64)
					value, ok := raw.(bool)
					if err != nil || !ok || key != strconv.FormatInt(id, 10) {
						return nil, gameplay.Deny("invalid selected market")
					}
					excluded[id] = value
				}
				return map[string]any{}, m.Context.Engine.MarketOneKey(r, excluded, op == "saveUnselected")
			})
		})
	}
}
