package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local backend rule: 3/4 configured stalls alternate +/-10% each UTC+8 day.
// Rates price new stock only; previously stocked batches keep their price.
func (e *Engine) MarketDaily(r *storage.Role) {
	if Get(r, Key(2004, 994)) == 0 {
		return
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["market:rumor-day"]; ok && old >= day {
		return
	}
	ids := []int64{}
	for _, row := range e.Config.Tables["Market"] {
		ids = append(ids, row.N("tid"))
		r.Set(Key(9074, row.N("tid")), 0)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	counts := e.Config.Constants.A("MARKET_RUMOR_COUNT")
	if len(ids) > 0 && len(counts) > 0 {
		n := min(int64(len(ids)), gameconfig.Number(counts[day%int64(len(counts))]))
		start := (day + r.ID%int64(len(ids))) % int64(len(ids))
		for i := int64(0); i < n; i++ {
			value := int64(100)
			if (i+day)%2 != 0 {
				value = -100
			}
			r.Set(Key(9074, ids[(start+i)%int64(len(ids))]), value)
		}
	}
	state(r)["market:rumor-day"] = day
}

func (e *Engine) MarketRumorReward(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 996)) == 0 {
		return nil, Deny("market rumors locked")
	}
	owned := false
	for _, row := range e.Config.Tables["MarketCustomer"] {
		owned = owned || Get(r, Key(26074, row.N("tid"))) > 0
	}
	if !owned {
		return nil, Deny("unlock a market customer first")
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["market:rumor-claimed"]; ok && old >= day {
		return nil, Deny("rumor reward already claimed")
	}
	e.MarketDaily(r)
	var amount int64
	for _, row := range e.Config.Tables["Market"] {
		id := row.N("tid")
		if Get(r, Key(5074, id)) == 0 {
			continue
		}
		lv := e.marketLevel(id, Get(r, Key(5074, id)))
		ware := e.Config.Get("WareHouse", max(1, Get(r, 8074)))
		if lv == nil || ware == nil || row.N("time") <= 0 {
			return nil, Deny("invalid market yield configuration")
		}
		unit := (lv.N("piece_count")*(1000+ware.N("piece_rate")) + 999) / 1000
		var bonus int64
		for _, customer := range e.Config.Tables["MarketCustomer"] {
			if customer.N("type") == row.N("type") && Get(r, Key(26074, customer.N("tid"))) > 0 {
				bonus += customer.N("value")
			}
		}
		price := unit * row.N("price") * (1000 + bonus + Get(r, Key(9074, id))) / 1000000
		amount += price * e.Config.Constants.N("MARKET_RUMOR_REWARD") / row.N("time")
	}
	if amount <= 0 {
		return nil, Deny("build a market stall first")
	}
	a := NewAward()
	if err := e.Grant(r, a, 100011, amount); err != nil {
		return nil, err
	}
	state(r)["market:rumor-claimed"] = day
	r.Set(28074, e.Sec())
	return a, nil
}
