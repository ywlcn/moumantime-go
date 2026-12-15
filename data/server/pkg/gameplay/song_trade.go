package gameplay

import (
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Native _updatePriceChange projects these exact cycle arrays into prices.
func (e *Engine) songPriceCycleEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	round := Get(r, 42164)
	if round < 0 {
		return Deny("invalid song price round")
	}
	for _, goods := range e.Config.Tables["SongGoodsBase"] {
		for _, entry := range []struct {
			field    string
			up, down int64
		}{{"buy_change_rate", 6317, 6318}, {"sell_change_rate", 6319, 6320}} {
			rates := goods.A(entry.field)
			if len(rates) == 0 {
				return Deny("song price cycle unavailable")
			}
			value := gameconfig.Number(rates[round%int64(len(rates))])
			effect := entry.up
			if value < 0 {
				effect, value = entry.down, -value
			}
			if err := apply(effect, goods.N("tid"), value); err != nil {
				return err
			}
		}
	}
	return nil
}

// Integer floor matches Math.floor in the original price consumers, including
// a negative price adjustment. Intermediate multiplication must not overflow.
func songFloorProduct(a, b, divisor int64) (int64, error) {
	if divisor <= 0 {
		return 0, Deny("invalid song price divisor")
	}
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(n, big.NewInt(divisor), rem)
	if n.Sign() < 0 && rem.Sign() != 0 {
		q.Sub(q, big.NewInt(1))
	}
	if !q.IsInt64() || q.Int64() > songSafeMax || q.Int64() < -songSafeMax {
		return 0, Deny("song price overflow")
	}
	return q.Int64(), nil
}

func (e *Engine) songMarketSync(r *storage.Role) error {
	baseTime := Get(r, 1164)
	pricePeriod, supplyPeriod := e.Config.Constants.N("SONG_GOODS_PRICE_CHANGE_DURATION"), e.Config.Constants.N("SONG_SUPPLY_GOODS_DURATION")
	if baseTime < 0 || pricePeriod <= 0 || supplyPeriod <= 0 {
		return Deny("song market clock unavailable")
	}
	r.Set(42164, baseTime/pricePeriod)
	round := baseTime / supplyPeriod
	if round > Get(r, 41164) {
		for _, row := range e.Config.Tables["SongGoodsBuy"] {
			r.Set(Key(17164, row.N("tid")), 0)
		}
		r.Set(41164, round)
	}
	var heavy int64
	for _, row := range e.Config.Tables["SongGoodsBase"] {
		count := Get(r, Key(13005, row.N("tid")))
		weight, err := songFloorProduct(count, row.N("heavy"), 1)
		if err != nil || count < 0 || weight < 0 || heavy > songSafeMax-weight {
			return Deny("song cargo weight overflow")
		}
		heavy += weight
	}
	r.Set(11164, heavy)
	return nil
}

func (e *Engine) songMarketEffects(r *storage.Role) (map[int64]int64, error) {
	values := map[int64]int64{}
	err := e.companionEffects(r, func(effect, arg, value int64) error {
		if effect < 6316 || effect > 6336 {
			return nil
		}
		key := Key(effect, arg)
		if value < 0 || value > songSafeMax || values[key] > songSafeMax-value {
			return Deny("song market effect overflow")
		}
		values[key] += value
		return nil
	})
	return values, err
}

func (e *Engine) songBuyPrice(row gameconfig.Row, values map[int64]int64) (int64, error) {
	item := e.Config.Get("SongGoodsBase", row.N("item"))
	if item == nil {
		return 0, Deny("song goods configuration unavailable")
	}
	id, kind, area := item.N("tid"), item.N("type"), e.Config.Get("SongCity", row.N("city")).N("area")
	rate := values[Key(6317, id)] - values[Key(6318, id)] + values[Key(6322, kind)] - values[Key(6323, kind)] + values[Key(6326, area)] - values[Key(6327, area)]
	if rate < -999 || rate > 1000000 {
		return 0, Deny("song buy price rate unavailable")
	}
	return songFloorProduct(item.N("base_price"), 1000+rate, 1000)
}

func (e *Engine) songLocalBuy(r *storage.Role, city, item int64) gameconfig.Row {
	for _, row := range e.Config.Tables["SongGoodsBuy"] {
		if row.N("city") == city && row.N("item") == item && e.songRequire(r, row.A("unlock_con")) == nil {
			return row
		}
	}
	return nil
}

func (e *Engine) songSellPrice(row gameconfig.Row, values map[int64]int64, bargainValue int64) (int64, error) {
	item := e.Config.Get("SongGoodsBase", row.N("item"))
	if item == nil {
		return 0, Deny("song goods configuration unavailable")
	}
	id, kind, area := item.N("tid"), item.N("type"), e.Config.Get("SongCity", row.N("city")).N("area")
	rate := values[Key(6319, id)] - values[Key(6320, id)] + values[Key(6324, kind)] - values[Key(6325, kind)] + values[Key(6328, area)] - values[Key(6329, area)] + values[6334]
	fix := e.Config.Constants.N("SONG_BARGAIN_FIX_VALUE")
	if fix <= 0 || rate < -1000000 || rate > 1000000 || bargainValue < 0 || bargainValue > 1000000 {
		return 0, Deny("song sell price rate unavailable")
	}
	// Original bargain contribution is rate + bargainValue/fix; keep the
	// fraction until the final Math.floor rather than truncating it early.
	adjustment, err := songFloorProduct(row.N("sell_price")-item.N("base_price"), rate*fix+bargainValue, 1000*fix)
	if err != nil || adjustment > songSafeMax-row.N("sell_price") {
		return 0, Deny("song sell price overflow")
	}
	return row.N("sell_price") + adjustment, nil
}

type SongSale struct {
	AwardData  *Award `json:"awardData" msgpack:"awardData"`
	TotalPrice int64  `json:"totalPrice" msgpack:"totalPrice"`
	BaseCost   int64  `json:"baseCost" msgpack:"baseCost"`
	Bargain    bool   `json:"bargain" msgpack:"bargain"`
}

// Plan the complete batch on independent flat maps. A later invalid entry
// must not leak a preceding debit, quota change, or granted item.
func (e *Engine) SongTrade(r *storage.Role, sell bool, goods, counts []int64) (any, error) {
	copyRole := *r
	detachRoleCache(&copyRole)
	copyRole.Attributes = map[string]any{}
	for key, value := range r.Attributes {
		copyRole.Attributes[key] = value
	}
	copyRole.State = map[string]int64{}
	for key, value := range r.State {
		copyRole.State[key] = value
	}
	out, err := e.songTrade(&copyRole, sell, goods, counts)
	if err != nil {
		return nil, err
	}
	*r = copyRole
	return out, nil
}

func (e *Engine) songTrade(r *storage.Role, sell bool, goods, counts []int64) (any, error) {
	if Get(r, Key(2004, 5901)) == 0 || Get(r, Key(2004, 5908)) == 0 || Get(r, 6164) != 0 || Get(r, 54164) != 0 {
		return nil, Deny("song market locked or caravan travelling")
	}
	if len(goods) == 0 || len(goods) != len(counts) || len(goods) > len(e.Config.Tables["SongGoodsBase"]) {
		return nil, Deny("invalid song goods batch")
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	city := Get(r, 2164)
	if e.Config.Get("SongCity", city) == nil || Get(r, Key(73164, city)) == 0 {
		return nil, Deny("song current city unavailable")
	}
	values, err := e.songMarketEffects(r)
	if err != nil {
		return nil, err
	}
	car, err := e.SongCarAttributes(r)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	award := NewAward()
	sale := &SongSale{AwardData: award}
	var total, baseCost, quantity int64
	// One real server-side roll per sell batch; same-city goods never receive
	// a bargaining markup even when this batch also includes imported cargo.
	bargain := false
	if sell {
		rate := car.BargainRate + values[Key(6336, e.Config.Get("SongCity", city).N("area"))]
		roll, err := randomBelow(1000)
		if err != nil {
			return nil, err
		}
		bargain = roll < min(int64(1000), max(int64(0), rate))
	}
	for i, id := range goods {
		count := counts[i]
		if id <= 0 || count <= 0 || count > 1000000 || seen[id] {
			return nil, Deny("invalid or duplicated song goods")
		}
		seen[id] = true
		table := "SongGoodsBuy"
		if sell {
			table = "SongGoodsSell"
		}
		row := e.Config.Get(table, id)
		if row == nil || row.N("city") != city {
			return nil, Deny("song goods belong to another city")
		}
		item := row.N("item")
		owned, ownedCostCount, ownedCost := Get(r, Key(13005, item)), Get(r, Key(30164, item)), Get(r, Key(31164, item))
		if owned < 0 || owned != ownedCostCount || ownedCost < 0 || ownedCost > songSafeMax || owned > 0 && ownedCost == 0 || owned == 0 && ownedCost != 0 {
			return nil, Deny("song cargo cost basis unavailable")
		}
		var line int64
		if !sell {
			if err := e.songRequire(r, row.A("unlock_con")); err != nil {
				return nil, err
			}
			limit, err := songFloorProduct(row.N("buy_limit"), 1000+values[Key(6316, e.Config.Get("SongCity", city).N("area"))], 1000)
			if err != nil {
				return nil, err
			}
			if Get(r, Key(2004, 5914)) == 0 && (Get(r, Key(17164, id)) > limit-count) {
				return nil, Deny("song city stock exhausted")
			}
			price, err := e.songBuyPrice(row, values)
			if err != nil || price <= 0 {
				return nil, Deny("song buy price unavailable")
			}
			line, err = songFloorProduct(price, count, 1)
			if err != nil {
				return nil, err
			}
			if err := Spend(r, e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM"), line); err != nil {
				return nil, err
			}
			if err := e.Grant(r, award, item, count); err != nil {
				return nil, err
			}
			for _, pair := range [][2]int64{{Key(30164, item), count}, {Key(31164, item), line}, {Key(16164, id), count}, {Key(17164, id), count}, {Key(47164, item), count}} {
				if err := songCounter(r, pair[0], pair[1]); err != nil {
					return nil, err
				}
			}
		} else {
			if count > owned {
				return nil, Deny("song cargo insufficient")
			}
			local := e.songLocalBuy(r, city, item)
			var price int64
			if local != nil {
				price, err = e.songBuyPrice(local, values)
			} else {
				price, err = e.songSellPrice(row, values, 0)
				// price / weighted average must strictly exceed the original
				// minimum ratio before a bargaining bonus is considered.
				left := new(big.Int).Mul(big.NewInt(price), big.NewInt(ownedCostCount))
				left.Mul(left, big.NewInt(1000))
				right := new(big.Int).Mul(big.NewInt(ownedCost), big.NewInt(e.Config.Constants.N("SONG_MINIMUM_PRICE_RATIO")))
				if err == nil && left.Cmp(right) <= 0 {
					return nil, Deny("song sale below minimum profit ratio")
				}
				if err == nil && bargain {
					price, err = e.songSellPrice(row, values, car.Bargain)
					sale.Bargain = true
				}
			}
			if err != nil || price <= 0 {
				return nil, Deny("song sale price unavailable")
			}
			line, err = songFloorProduct(price, count, 1)
			if err != nil {
				return nil, err
			}
			cost, err := songFloorProduct(ownedCost, count, ownedCostCount)
			if err != nil || baseCost > songSafeMax-cost {
				return nil, Deny("song cost basis overflow")
			}
			baseCost += cost
			if err := Spend(r, item, count); err != nil {
				return nil, err
			}
			r.Set(Key(30164, item), ownedCostCount-count)
			r.Set(Key(31164, item), ownedCost-cost)
		}
		if total > songSafeMax-line || quantity > songSafeMax-count {
			return nil, Deny("song trade total overflow")
		}
		total += line
		quantity += count
	}
	if sell {
		if err := e.Grant(r, award, e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM"), total); err != nil {
			return nil, err
		}
		for _, pair := range [][2]int64{{38164, quantity}, {39164, total}, {33164, total}} {
			if err := songCounter(r, pair[0], pair[1]); err != nil {
				return nil, err
			}
		}
		r.Set(34164, max(Get(r, 34164), Get(r, 33164)))
		sale.TotalPrice, sale.BaseCost = total, baseCost
	} else if err := songCounter(r, 37164, quantity); err != nil {
		return nil, err
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	if !sell && Get(r, 11164) > car.Heavy {
		return nil, Deny("song cargo exceeds vehicle capacity")
	}
	if sell {
		return sale, nil
	}
	return award, nil
}
