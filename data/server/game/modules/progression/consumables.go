package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerConsumables(reg *message.Registry) {
	reg.Register("item", "oneKeyUse", func(s *message.Session, q proto.Request) (message.Result, error) {
		var packetBefore []gameplay.SystemPacketPending
		result, resultErr := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			var pendingErr error
			packetBefore, pendingErr = m.Context.Engine.SystemRedPacketPending(r)
			if pendingErr != nil {
				return nil, pendingErr
			}
			list, ok := q.Data.([]any)
			if !ok || len(list) > 100 {
				return nil, gameplay.Deny("invalid item batch")
			}
			entries := []gameplay.ItemUseEntry{}
			for _, raw := range list {
				obj, err := message.Object(raw)
				if err != nil {
					return nil, gameplay.Deny("invalid batch entry")
				}
				id, a := message.Integer(obj["tid"])
				count, b := message.Integer(obj["count"])
				if !a || !b {
					return nil, gameplay.Deny("invalid batch arguments")
				}
				entry := gameplay.ItemUseEntry{ID: id, Count: count}
				if value, exists := obj["index"]; exists && value != nil {
					index, ok := message.Integer(value)
					if !ok {
						return nil, gameplay.Deny("invalid reward index")
					}
					entry.Index = &index
				}
				entries = append(entries, entry)
			}
			return m.Context.Engine.UseItems(r, entries)
		})
		return m.systemPacketPendingResult(s, result, resultErr, packetBefore)
	})
	reg.Register("item", "mergeItem", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid merge request")
			}
			id, a := message.Integer(obj["tid"])
			count, b := message.Integer(obj["count"])
			if !a || !b {
				return nil, gameplay.Deny("invalid merge arguments")
			}
			// Activity-specific recipes are not interchangeable with static recipes.
			if raw, exists := obj["activityId"]; exists && raw != nil {
				activity, ok := message.Integer(raw)
				if !ok || activity != 0 {
					return nil, gameplay.Deny("activity merge recipe unavailable")
				}
			}
			return m.Context.Engine.MergeItem(r, id, count)
		})
	})
	reg.Register("item", "recoverItem", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		var id int64
		var ok bool
		if err == nil {
			id, ok = message.Integer(obj["tid"])
		}
		if err != nil || !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid recovery request")}, nil
		}
		if id == 178002 {
			return m.teamWestLandRecoverItem(s, q)
		}
		// The map asks for every effect-11 item as it appears. Unknown ids used
		// to take a full role transaction and then refuse, which held the
		// entrance queue on the loading lock.
		if !supportedRecoveryItem(id) {
			return message.Result{Response: proto.Refuse(q.Sequence, fmt.Sprintf("recovery module unavailable tid=%d", id))}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid recovery request")
			}
			id, ok := message.Integer(obj["tid"])
			if ok && id == 101040 {
				return map[string]any{}, m.Context.Engine.WarRecoverItem(r)
			}
			if ok && id == 135002 {
				return map[string]any{}, m.Context.Engine.MusterArmyRecoverItem(r)
			}
			if ok && id == 167002 {
				return map[string]any{}, m.Context.Engine.ZhuoluRecoverItem(r)
			}
			if ok && id == 129004 {
				return map[string]any{}, m.Context.Engine.MiniGameRecoverItem(r)
			}
			if ok && id == 170120 {
				return map[string]any{}, m.Context.Engine.WonderlandRecoverItem(r)
			}
			if ok && id == 176052 {
				return map[string]any{}, m.Context.Engine.ChaosJourneyRecoverItem(r)
			}
			if ok && id == 177109 {
				return map[string]any{}, m.Context.Engine.JoyLifeSkyRepairRecoverItem(r)
			}
			if ok && id == 173112 {
				return map[string]any{}, m.Context.Engine.JoyLifeCivilizationRecoverItem(r)
			}
			if ok && id == 155011 {
				return map[string]any{}, m.Context.Engine.JoyLifeRecoverItem(r)
			}
			if ok && id == 156102 {
				return map[string]any{}, m.Context.Engine.LocalEvergrandeRecoverItem(r)
			}
			if ok && id == 125010 {
				return map[string]any{}, m.Context.Engine.LocalFourSeaRecoverItem(r)
			}
			if ok && id == 137012 {
				return map[string]any{}, m.Context.Engine.FiveHillLocalRecoverItem(r)
			}
			if ok && id == 154000 && gameplay.Get(r, gameplay.Key(2004, 5901)) != 0 {
				return map[string]any{}, m.Context.Engine.SongTravelSync(r)
			}
			mod := int64(0)
			switch id {
			case 101037:
				mod = 114
			case 101038:
				mod = 951
			case 101046, 101058:
				mod = 998
			case 110203:
				mod = 3101
			}
			if !ok || mod == 0 || gameplay.Get(r, gameplay.Key(2004, mod)) == 0 {
				return nil, gameplay.Deny(fmt.Sprintf("recovery module unavailable tid=%d", id))
			}
			return map[string]any{}, m.Context.Engine.MainlineDerived(r)
		})
	})
	reg.Register("item", "useItem", func(s *message.Session, q proto.Request) (message.Result, error) {
		var packetBefore []gameplay.SystemPacketPending
		result, resultErr := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			var pendingErr error
			packetBefore, pendingErr = m.Context.Engine.SystemRedPacketPending(r)
			if pendingErr != nil {
				return nil, pendingErr
			}
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid consumable request")
			}
			id, a := message.Integer(v["tid"])
			count, b := message.Integer(v["count"])
			if !a || !b {
				return nil, gameplay.Deny("invalid consumable parameters")
			}
			effect := m.Context.Engine.Config.Get("Item", id).N("effect")
			if effect == 23 || id == 110271 && effect == 25 {
				if v["arg1"] == nil {
					v["arg1"] = []any{}
				}
				if v["arg2"] == nil {
					v["arg2"] = []any{}
				}
			}
			targets, err := integers(v["arg1"])
			if err != nil {
				return nil, err
			}
			counts, err := integers(v["arg2"])
			if err != nil {
				return nil, err
			}
			if m.Context.Engine.Config.Get("Item", id).N("effect") == 6 {
				value, err := m.Context.Engine.UseResearchSpeedUp(r, id, count, targets, counts)
				return map[string]any{"value": value, "award": gameplay.NewAward()}, err
			}
			award, err := m.Context.Engine.UseItem(r, id, count, targets, counts)
			return map[string]any{"award": award}, err
		})
		// Native item.useItem increments WarDt.boxRecord after applying Changed.
		// Hide the sender delta; committed totals stay visible to peers and login.
		if resultErr == nil && result.Response.Code == nil {
			changed := []any{}
			for i := 0; i < len(result.Response.Changed); i += 2 {
				key, ok := message.Integer(result.Response.Changed[i])
				if !ok || key%100000 != 4041 {
					changed = append(changed, result.Response.Changed[i], result.Response.Changed[i+1])
				}
			}
			result.Response.Changed = changed
		}
		return m.systemPacketPendingResult(s, result, resultErr, packetBefore)
	})
}

func supportedRecoveryItem(id int64) bool {
	switch id {
	case 101037, 101038, 101040, 101046, 101058, 110203, 125010, 129004, 135002, 137012, 154000, 155011, 156102, 167002, 170120, 173112, 176052, 177109:
		return true
	default:
		return false
	}
}
