package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) marketLevel(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["MarketLv"] {
		if row.N("item") == id && row.N("lv") == lv {
			return row
		}
	}
	return nil
}

func (e *Engine) MarketBuild(r *storage.Role, id int64, upgrade bool) error {
	row := e.Config.Get("Market", id)
	if Get(r, Key(2004, 990)) == 0 || row == nil {
		return Deny("market locked")
	}
	lv := Get(r, Key(5074, id))
	if !upgrade {
		if lv > 0 {
			return nil
		}
		if Get(r, Key(2020, row.N("build"))) < row.N("build_lv") {
			return Deny("market building level insufficient")
		}
		r.Set(Key(5074, id), 1)
	} else {
		current := e.marketLevel(id, lv)
		if lv == 0 || current == nil || e.marketLevel(id, lv+1) == nil {
			return Deny("market upgrade unavailable")
		}
		if Get(r, Key(2020, current.N("build"))) < current.N("build_lv") || Get(r, Key(6074, id)) < current.N("sell") {
			return Deny("market upgrade requirements incomplete")
		}
		if err := Spend(r, e.Config.Constants.N("MARKET_LV_COST_ITEM"), current.N("cost_count")); err != nil {
			return err
		}
		r.Set(Key(5074, id), lv+1)
	}
	r.Set(7074, Get(r, 7074)+1)
	return nil
}

// Settle each slot using the price and resource amount captured when stocked.
// Later stall/warehouse upgrades cannot reprice already sold goods.
func (e *Engine) settleMarket(r *storage.Role, id int64) error {
	if err := e.MarketStockCountSync(r); err != nil {
		return err
	}
	row := e.Config.Get("Market", id)
	if row == nil || row.N("time") <= 0 {
		return Deny("invalid market")
	}
	last := Get(r, Key(1074, id))
	if last <= 0 || e.Sec() <= last {
		return nil
	}
	budget := (e.Sec() - last) / row.N("time")
	sold := int64(0)
	for slot := int64(1); slot <= e.Config.Constants.N("MARKET_SLOT_LIMIT"); slot++ {
		key := id*100 + slot
		stock := Get(r, Key(2074, key))
		n := min(stock, budget-sold)
		if n <= 0 {
			continue
		}
		price := state(r)[fmt.Sprintf("market:price:%d", key)]
		if price <= 0 {
			return Deny("market stock price missing")
		}
		r.Set(Key(2074, key), stock-n)
		r.Set(Key(3074, id), Get(r, Key(3074, id))+n)
		r.Set(Key(4074, id), Get(r, Key(4074, id))+price*n)
		r.Set(Key(6074, id), Get(r, Key(6074, id))+n)
		r.Set(Key(30074, id), Get(r, Key(30074, id))+n)
		sold += n
	}
	if sold > 0 {
		r.Set(Key(1074, id), last+sold*row.N("time"))
		r.Set(31074, Get(r, 31074)+sold)
	}
	return nil
}

func (e *Engine) MarketStock(r *storage.Role, id int64, slots, counts []int64) error {
	return e.marketStock(r, id, slots, counts, false)
}

func (e *Engine) marketStock(r *storage.Role, id int64, slots, counts []int64, settlePriceChange bool) error {
	if id == 100002 && state(r)["market:guide-pending"] > 0 {
		return Deny("settle tutorial batch before stocking")
	}
	if Get(r, Key(2004, 990)) == 0 || Get(r, Key(5074, id)) == 0 || len(slots) == 0 || len(slots) != len(counts) || len(slots) > 20 {
		return Deny("invalid stock request")
	}
	if err := e.settleMarket(r, id); err != nil {
		return err
	}
	row := e.Config.Get("Market", id)
	lv := e.marketLevel(id, Get(r, Key(5074, id)))
	ware := e.Config.Get("WareHouse", max(1, Get(r, 8074)))
	if lv == nil || ware == nil {
		return Deny("market config missing")
	}
	unit := (lv.N("piece_count")*(1000+ware.N("piece_rate")) + 999) / 1000
	var customerBonus int64
	for _, customer := range e.Config.Tables["MarketCustomer"] {
		if customer.N("type") == row.N("type") && Get(r, Key(26074, customer.N("tid"))) > 0 {
			customerBonus += customer.N("value")
		}
	}
	wonderBonus, err := e.wonderMarketBonus(r)
	if err != nil {
		return err
	}
	price := unit * row.N("price") * (1000 + customerBonus + Get(r, Key(9074, id)) + wonderBonus) / 1000000
	if unit < 1 || price < 1 || unit > 1000000000000 {
		return Deny("invalid market unit")
	}
	seen := map[int64]bool{}
	total := int64(0)
	stockBefore := int64(0)
	for i := int64(1); i <= 20; i++ {
		stockBefore += Get(r, Key(2074, id*100+i))
	}
	for i, slot := range slots {
		n := counts[i]
		if slot < 1 || slot > 20 || seen[slot] || n < 1 || n > ware.N("slot_max") {
			return Deny("invalid stock slot")
		}
		seen[slot] = true
		key := id*100 + slot
		old := Get(r, Key(2074, key))
		if old+n > ware.N("slot_max") {
			return Deny("market slot full")
		}
		pk := fmt.Sprintf("market:price:%d", key)
		if old > 0 && state(r)[pk] != price {
			// One-key restock sells the leftover at the price it was listed,
			// then fills the slot at the current price. A manual listing still
			// has to wait, so two prices are never mixed in one pile.
			if !settlePriceChange {
				return Deny("settle old stock before changing price")
			}
			pay := state(r)[pk]
			if pay <= 0 {
				pay = price
			}
			if pay < 1 || old > 9007199254740991/pay || Get(r, Key(4074, id)) > 9007199254740991-pay*old || Get(r, 31074) > 9007199254740991-old {
				return Deny("market proceeds overflow")
			}
			r.Set(Key(2074, key), 0)
			r.Set(Key(3074, id), Get(r, Key(3074, id))+old)
			r.Set(Key(4074, id), Get(r, Key(4074, id))+pay*old)
			r.Set(Key(6074, id), Get(r, Key(6074, id))+old)
			r.Set(Key(30074, id), Get(r, Key(30074, id))+old)
			r.Set(31074, Get(r, 31074)+old)
			old = 0
		}
		state(r)[pk] = price
		r.Set(Key(2074, key), old+n)
		total += n
	}
	if err := Spend(r, id, total*unit); err != nil {
		return err
	}
	if total > 9007199254740991-Get(r, 15074) {
		return Deny("market stock counter overflow")
	}
	r.Set(15074, Get(r, 15074)+total)
	if stockBefore == 0 {
		r.Set(Key(1074, id), e.Sec())
	}
	return nil
}

// Native condition 26 reads MARKET_SELL_COUNT (15074), whose task is listing
// goods. Old builds incorrectly counted sold units. Their sold units plus
// still-stocked, priced units recover the actual stocked total exactly once.
func (e *Engine) MarketStockCountSync(r *storage.Role) error {
	if state(r)["market:stock-count-v1"] != 0 {
		return nil
	}
	count := Get(r, 15074)
	for _, row := range e.Config.Tables["Market"] {
		id := row.N("tid")
		if Get(r, Key(5074, id)) <= 0 || Get(r, Key(1074, id)) <= 0 {
			continue
		}
		for slot := int64(1); slot <= e.Config.Constants.N("MARKET_SLOT_LIMIT"); slot++ {
			key := id*100 + slot
			n := Get(r, Key(2074, key))
			if n <= 0 || state(r)[fmt.Sprintf("market:price:%d", key)] <= 0 {
				continue
			}
			if n > 9007199254740991-count {
				return Deny("legacy market stock counter overflow")
			}
			count += n
		}
	}
	r.Set(15074, count)
	state(r)["market:stock-count-v1"] = 1
	return nil
}

func (e *Engine) MarketAward(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 990)) == 0 {
		return nil, Deny("market locked")
	}
	out := []any{}
	for _, row := range e.Config.Tables["Market"] {
		id := row.N("tid")
		if Get(r, Key(5074, id)) == 0 {
			continue
		}
		if err := e.settleMarket(r, id); err != nil {
			return nil, err
		}
		money, count := Get(r, Key(4074, id)), Get(r, Key(3074, id))
		if money == 0 {
			continue
		}
		if err := e.Grant(r, NewAward(), 100011, money); err != nil {
			return nil, err
		}
		if Get(r, 13074) == -1 {
			bonus := money * e.Config.Constants.N("MARKET_POT_SAVE_RATE") / 1000
			if bonus > 0 && Get(r, 12074) <= 9007199254740991-bonus {
				r.Set(12074, Get(r, 12074)+bonus)
			}
		}
		out = append(out, map[string]any{"tid": id, "money": money, "count": count})
		r.Set(23074, Get(r, 23074)+money)
		r.Set(Key(4074, id), 0)
		r.Set(Key(3074, id), 0)
	}
	return out, nil
}

func (e *Engine) MarketWarehouse(r *storage.Role) error {
	row := e.Config.Get("WareHouse", max(1, Get(r, 8074)))
	if Get(r, Key(2004, 990)) == 0 || row == nil || e.Config.Get("WareHouse", row.N("tid")+1) == nil {
		return Deny("warehouse unavailable")
	}
	if Get(r, 7074) < row.N("total_lv") {
		return Deny("market total level insufficient")
	}
	if row.N("cost_count") > 0 {
		if err := Spend(r, row.N("cost"), row.N("cost_count")); err != nil {
			return err
		}
	}
	r.Set(8074, row.N("tid")+1)
	return nil
}
