package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerAssistantPreferences(reg *message.Registry) {
	reg.Register("assistant", "figureLevelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid assistant figure request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid assistant figure")
			}
			return map[string]any{}, m.Context.Engine.UpgradeAssistantFigure(r, id)
		})
	})
	reg.Register("assistant", "startUseTry", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("unexpected trial arguments")
				}
			}
			return map[string]any{}, m.Context.Engine.StartAssistantTrial(r)
		})
	})
	reg.Register("assistant", "saveSwitchInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			list, ok := q.Data.([]any)
			if !ok || len(list) > len(m.Context.Engine.Config.Tables["ButlerFun"]) {
				return nil, gameplay.Deny("invalid assistant switches")
			}
			entries := []gameplay.AssistantSwitch{}
			for _, raw := range list {
				obj, err := message.Object(raw)
				if err != nil || len(obj) != 2 {
					return nil, gameplay.Deny("invalid assistant switch")
				}
				id, a := message.Integer(obj["key"])
				open, b := obj["openFlag"].(bool)
				if !a || !b {
					return nil, gameplay.Deny("invalid assistant switch fields")
				}
				entries = append(entries, gameplay.AssistantSwitch{ID: id, Open: open})
			}
			return map[string]any{}, m.Context.Engine.SaveAssistantSwitches(r, entries)
		})
	})
	reg.Register("assistant", "useFigure", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid assistant figure request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid assistant figure id")
			}
			return map[string]any{}, m.Context.Engine.UseAssistantFigure(r, id)
		})
	})
	reg.Register("assistant", "saveBuyGoodsInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			list, ok := q.Data.([]any)
			if !ok || len(list) > len(m.Context.Engine.Config.Tables["Shop"]) {
				return nil, gameplay.Deny("invalid assistant shop list")
			}
			entries := make([]gameplay.ShopEntry, 0, len(list))
			for _, raw := range list {
				obj, err := message.Object(raw)
				if err != nil || len(obj) != 2 {
					return nil, gameplay.Deny("invalid assistant shop entry")
				}
				id, idOK := message.Integer(obj["goodsId"])
				count, countOK := message.Integer(obj["buyCnt"])
				if !idOK || !countOK {
					return nil, gameplay.Deny("invalid assistant shop integer")
				}
				entries = append(entries, gameplay.ShopEntry{ID: id, Count: count})
			}
			return map[string]any{}, m.Context.Engine.SaveAssistantShop(r, entries)
		})
	})
}
