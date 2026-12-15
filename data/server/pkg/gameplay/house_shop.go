package gameplay

import (
	"math/rand"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local policy for the shipped disabled shop and empty HouseEvent table.
// Prices, currencies, furniture and refresh costs still come from the client.
func (e *Engine) HouseDaily(r *storage.Role) {
	if Get(r, Key(2004, 6120)) == 0 {
		return
	}
	r.Set(Key(2004, 6121), 1)
	day := (e.Sec() + 8*3600) / 86400
	if state(r)["house:shop:day"] != day || Get(r, Key(6300, 1)) == 0 {
		state(r)["house:shop:day"] = day
		r.Set(5300, 0)
		e.houseStock(r)
	}
	if state(r)["house:npc:day"] != day {
		state(r)["house:npc:day"] = day
		for id := int64(1); id <= 2; id++ {
			r.Set(Key(10300, id), 1)
		}
	}
}

func (e *Engine) houseStock(r *storage.Role) {
	rows := []gameconfig.Row{}
	for _, row := range e.Config.Tables["HouseItem"] {
		if row.N("banType") == 0 && Get(r, Key(18300, row.N("scene"))) > 0 && row.N("shop_cost") > 0 && row.N("piece") > 0 {
			rows = append(rows, row)
		}
	}
	rng := rand.New(rand.NewSource(r.ID ^ state(r)["house:shop:day"]*1009 ^ Get(r, 5300)*9176))
	rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	for i := 0; i < 6; i++ {
		id := int64(0)
		if i < len(rows) {
			id = rows[i].N("tid")
		}
		r.Set(Key(6300, int64(i+1)), id)
		r.Set(Key(7300, int64(i+1)), 0)
	}
}

func (e *Engine) HouseShopRefresh(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 6120)) == 0 {
		return nil, Deny("house locked")
	}
	e.HouseDaily(r)
	n := Get(r, 5300)
	costs := e.Config.Constants.A("HOUSE_SHOP_COST_COUNT")
	if n >= e.Config.Constants.N("HOUSE_SHOP_REFRESH_COUNT") || len(costs) == 0 {
		return nil, Deny("shop refresh limit")
	}
	if err := Spend(r, e.Config.Constants.N("HOUSE_SHOP_COST_ITEM"), gameconfig.Number(costs[min(n, int64(len(costs)-1))])); err != nil {
		return nil, err
	}
	r.Set(5300, n+1)
	e.houseStock(r)
	return map[string]any{}, nil
}

func (e *Engine) HouseShopBuy(r *storage.Role, idx int64) (any, error) {
	if Get(r, Key(2004, 6120)) == 0 || idx < 1 || idx > 6 {
		return nil, Deny("invalid shop slot")
	}
	e.HouseDaily(r)
	row := e.Config.Get("HouseItem", Get(r, Key(6300, idx)))
	if row == nil || Get(r, Key(7300, idx)) != 0 {
		return nil, Deny("shop item unavailable")
	}
	count := e.Config.Get("HouseItemQuality", e.Config.Get("Item", row.N("tid")).N("quality")).N("active_count")
	if count <= 0 {
		return nil, Deny("invalid furniture quality")
	}
	if err := Spend(r, row.N("shop_item"), row.N("shop_cost")); err != nil {
		return nil, err
	}
	a := NewAward()
	if err := e.Grant(r, a, row.N("piece"), count); err != nil {
		return nil, err
	}
	r.Set(Key(7300, idx), 1)
	return a, nil
}

func (e *Engine) HouseNpcAward(r *storage.Role, id int64) (any, error) {
	if Get(r, Key(2004, 6120)) == 0 || id < 1 || id > 2 {
		return nil, Deny("invalid house visitor")
	}
	e.HouseDaily(r)
	a := NewAward()
	if Get(r, Key(10300, id)) == 0 {
		return a, nil
	}
	// One chapter-one draw ticket per visitor, two visitors per server day.
	item := e.Config.Get("HouseChapter", 1).N("cost_item")
	if item <= 0 {
		return nil, Deny("visitor reward unavailable")
	}
	if err := e.Grant(r, a, item, 1); err != nil {
		return nil, err
	}
	r.Set(Key(10300, id), 0)
	return a, nil
}
