package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func inventIn(list []int64, id int64) bool {
	for _, n := range list {
		if n == id {
			return true
		}
	}
	return false
}
func (e *Engine) inventTradeList(w *InventMarket, actor *storage.Role, op string, q InventTradeRequest) (any, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Page > 1000 || q.SortType < 0 || q.SortType > 2 {
		return nil, Deny("invalid invention market page or sorting")
	}
	rows := []InventListing{}
	for id, v := range w.Listings {
		if v.Server != Get(actor, 1061) || v.Listing.SaleEndTime < e.Sec() {
			continue
		}
		if op == "getMyTradeList" && v.SellerAccount != actor.Account {
			continue
		}
		out, err := e.inventListingView(w, actor, id)
		if err != nil {
			return nil, err
		}
		def := e.Config.Get("Invent", out.Invent.Tid)
		if def == nil {
			return nil, Deny("invalid persisted market invention")
		}
		if op != "getMyTradeList" {
			if len(q.Tids) > 0 && !inventIn(q.Tids, out.Invent.Tid) || q.SellerID > 0 && (out.SellerID == 0 || out.SellerID != q.SellerID) || q.TypeID > 0 && def.N("type") != q.TypeID || q.SlotID > 0 && def.N("slot_type") != q.SlotID || len(q.Effects) > 0 && !inventIn(q.Effects, out.Invent.EffectID) || len(q.Qualities) > 0 && !inventIn(q.Qualities, def.N("quality")) || q.Favorite && !out.Favorite {
				continue
			}
			if len(q.PropEffects) > 0 || len(q.FixProps) > 0 {
				matched := false
				for _, prop := range out.Invent.PropList {
					cfg := e.Config.Get("InventProp", prop.Prop)
					if inventIn(q.PropEffects, cfg.N("effect")) || cfg.N("effect") == 7002 && inventIn(q.FixProps, cfg.N("effect_param")) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
		}
		rows = append(rows, out)
	}
	sort.Slice(rows, func(i, j int) bool {
		var a, b int64
		switch q.SortType {
		case 0:
			a, b = rows[i].Invent.Power, rows[j].Invent.Power
		case 1:
			a, b = rows[i].CollectNum, rows[j].CollectNum
		case 2:
			a, b = rows[i].Price, rows[j].Price
		}
		if a == b {
			return rows[i].InventID < rows[j].InventID
		}
		if q.SortAsc {
			return a < b
		}
		return a > b
	})
	if op == "getMyTradeList" {
		return map[string]any{"list": rows}, nil
	}
	total := len(rows)
	start := min(total, int((q.Page-1)*20))
	end := min(total, start+20)
	return map[string]any{"list": rows[start:end], "page": q.Page, "total": int64(total)}, nil
}
