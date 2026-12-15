package house

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "house" }
func (m *Module) RegisterHandlers(reg *message.Registry) {
	reg.Register("house", "releaseRecord", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			ids := []int64{}
			for _, row := range m.Context.Engine.Config.Tables["HouseItem"] {
				if row.N("banType") == 0 {
					ids = append(ids, row.N("tid"))
				}
			}
			return map[string]any{"unlockItemIds": ids}, nil
		})
	})
	reg.Register("house", "adDraw", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid house ad request")
			}
			id, ok := message.Integer(v["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid chapter")
			}
			return m.Context.Engine.HouseAdDraw(r, id)
		})
	})
	for _, op := range []string{"shopRefresh", "shopBuy", "gainNpcAward"} {
		op := op
		reg.Register("house", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if op == "shopRefresh" {
					return m.Context.Engine.HouseShopRefresh(r)
				}
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid house request")
				}
				key := "tid"
				if op == "shopBuy" {
					key = "idx"
				}
				id, ok := message.Integer(v[key])
				if !ok {
					return nil, gameplay.Deny("invalid house identifier")
				}
				if op == "shopBuy" {
					return m.Context.Engine.HouseShopBuy(r, id)
				}
				return m.Context.Engine.HouseNpcAward(r, id)
			})
		})
	}
	reg.Register("house", "activeAndLvUpAll", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.HouseUpgradeAll(r) })
	})
	reg.Register("house", "draw", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid house draw")
			}
			id, a := message.Integer(v["tid"])
			item, b := message.Integer(v["useItem"])
			count, c := message.Integer(v["count"])
			if !a || !b || !c {
				return nil, gameplay.Deny("invalid house draw arguments")
			}
			return m.Context.Engine.HouseDraw(r, id, item, count)
		})
	})
	for _, op := range []string{"itemActive", "itemLvUp", "houseLvUp", "suitLvUp", "sceneUnlock", "houseItemShow"} {
		op := op
		reg.Register("house", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				empty := map[string]any{}
				if op == "houseLvUp" {
					return empty, e.HouseLevel(r)
				}
				if op == "houseItemShow" {
					list, ok := q.Data.([]any)
					if !ok {
						return nil, gameplay.Deny("invalid placement list")
					}
					placements := []gameplay.HousePlacement{}
					for _, raw := range list {
						v, err := message.Object(raw)
						if err != nil {
							return nil, gameplay.Deny("invalid placement")
						}
						scene, a := message.Integer(v["scene"])
						slot, b := message.Integer(v["slot"])
						item := int64(0)
						if x, exists := v["item"]; exists {
							var c bool
							item, c = message.Integer(x)
							if !c {
								return nil, gameplay.Deny("invalid furniture ID")
							}
						}
						if !a || !b {
							return nil, gameplay.Deny("invalid scene or slot")
						}
						placements = append(placements, gameplay.HousePlacement{Scene: scene, Slot: slot, Item: item})
					}
					return empty, e.HouseShow(r, placements)
				}
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid house request")
				}
				id, ok := message.Integer(v["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid house ID")
				}
				switch op {
				case "itemActive":
					err = e.HouseItemUp(r, id, true)
				case "itemLvUp":
					err = e.HouseItemUp(r, id, false)
				case "suitLvUp":
					err = e.HouseSuit(r, id)
				case "sceneUnlock":
					err = e.HouseScene(r, id)
				}
				return empty, err
			})
		})
	}
}
