package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) MarketCustomer(r *storage.Role, id int64) error {
	row := e.Config.Get("MarketCustomer", id)
	if Get(r, Key(2004, 990)) == 0 || row == nil || Get(r, Key(1022, id)) == 0 {
		return Deny("market customer unavailable")
	}
	if mod := row.N("unlockMod"); mod > 0 && Get(r, Key(2004, mod)) == 0 {
		return Deny("market customer locked")
	}
	r.Set(Key(26074, id), 1)
	return nil
}

// The client sends excluded=true. Quantities always come from server inventory
// and configured capacity. All selected stalls share the enclosing transaction.
func (e *Engine) MarketOneKey(r *storage.Role, excluded map[int64]bool, saveOnly bool) error {
	if Get(r, Key(2004, 990)) == 0 || len(excluded) == 0 || len(excluded) > len(e.Config.Tables["Market"]) {
		return Deny("invalid market selection")
	}
	// 17074 is only the client's local toggle. The pot entitlement is 13074 == -1.
	if !saveOnly && Get(r, 13074) != -1 {
		return Deny("market one-key locked")
	}
	ids := make([]int64, 0, len(excluded))
	for id := range excluded {
		if e.Config.Get("Market", id) == nil || Get(r, Key(5074, id)) <= 0 {
			return Deny("selected market unavailable")
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		r.Set(Key(36074, id), excluded[id])
		if saveOnly || excluded[id] {
			continue
		}
		if err := e.settleMarket(r, id); err != nil {
			return err
		}
		lv := e.marketLevel(id, Get(r, Key(5074, id)))
		ware := e.Config.Get("WareHouse", max(1, Get(r, 8074)))
		if lv == nil || ware == nil {
			return Deny("market config missing")
		}
		unit := (lv.N("piece_count")*(1000+ware.N("piece_rate")) + 999) / 1000
		if unit <= 0 {
			return Deny("invalid market piece count")
		}
		available := Get(r, Key(13005, id)) / unit
		slots, counts := []int64{}, []int64{}
		for slot := int64(1); slot <= e.Config.Constants.N("MARKET_SLOT_LIMIT") && available > 0; slot++ {
			count := min(available, ware.N("slot_max")-Get(r, Key(2074, id*100+slot)))
			if count <= 0 {
				continue
			}
			slots = append(slots, slot)
			counts = append(counts, count)
			available -= count
		}
		if len(slots) > 0 {
			if err := e.marketStock(r, id, slots, counts, true); err != nil {
				return err
			}
		}
	}
	return nil
}
