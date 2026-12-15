package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"time"
)

type ShopEntry struct{ ID, Count int64 }

// Client reset_type: 0 lifetime, 1 daily, 2 weekly, 3 monthly.
// The compatibility calendar matches the existing UTC+8 daily reset.
func (e *Engine) ShopReset(r *storage.Role) {
	day := (e.Sec() + 8*3600) / 86400
	now := time.Unix(e.Sec(), 0).In(time.FixedZone("UTC+8", 8*3600))
	periods := map[int64]int64{1: day, 2: (day + 3) / 7, 3: int64(now.Year()*12 + int(now.Month()))}
	for kind, period := range periods {
		key := "shop:period:" + strconv.FormatInt(kind, 10)
		old, exists := state(r)[key]
		if exists && period <= old {
			continue
		}
		if exists {
			for _, row := range e.Config.Tables["Shop"] {
				if row.N("reset_type") == kind {
					r.Set(Key(1018, row.N("tid")), 0)
				}
			}
		}
		state(r)[key] = period
	}
}

func (e *Engine) ShopBuyNoUse(r *storage.Role, entries []ShopEntry) ([]*Award, error) {
	return e.shopBuy(r, entries, false)
}

func (e *Engine) ShopBuy(r *storage.Role, entries []ShopEntry) ([]*Award, error) {
	return e.shopBuy(r, entries, true)
}

func (e *Engine) shopBuy(r *storage.Role, entries []ShopEntry, autoUse bool) ([]*Award, error) {
	if len(entries) == 0 || len(entries) > 100 {
		return nil, Deny("invalid shop batch")
	}
	e.ShopReset(r)
	result := []*Award{}
	seen := map[int64]bool{}
	for _, entry := range entries {
		if seen[entry.ID] || entry.Count < 1 || entry.Count > 1000 {
			return nil, Deny("invalid shop count or duplicate entry")
		}
		seen[entry.ID] = true
		row := e.Config.Get("Shop", entry.ID)
		if row == nil {
			return nil, Deny("unknown shop entry")
		}
		item := e.Config.Get("Item", row.N("item"))
		// Client common shop popup labels only type 107 as buy-and-use.
		// Ordinary shop purchases retain consumables (including speed cards).
		useNow := autoUse && row.N("type") == 107
		if item == nil || (useNow && item.N("effect") != 0 && item.N("effect") != 2 && item.N("effect") != 8) {
			return nil, Deny("shop item automatic use is not supported")
		}
		kind := e.Config.Get("ShopType", row.N("type"))
		if kind == nil || (kind.N("unlock_mod") > 0 && Get(r, Key(2004, kind.N("unlock_mod"))) == 0) {
			return nil, Deny("shop locked")
		}
		if row.N("type") == 103 && Get(r, 1052) == 0 {
			return nil, Deny("union membership required")
		}
		if row.N("show_day") > e.ServerOpenDay(r) {
			return nil, Deny("shop not open yet")
		}
		for _, field := range []string{"condition", "ext_condition"} {
			if err := e.Require(r, row[field], 0); err != nil {
				return nil, err
			}
		}
		bought := Get(r, Key(1018, entry.ID))
		if bought < 0 || bought > 9007199254740991-entry.Count {
			return nil, Deny("shop count overflow")
		}
		limit := row.N("buy_limit")
		if curve := row.N("buy_stage_type"); curve > 0 {
			var err error
			limit, err = e.CurveValue(curve, Get(r, 5001))
			if err != nil {
				return nil, err
			}
		}
		if (row.N("buy_stage_type") > 0 || limit > 0) && bought+entry.Count > limit {
			return nil, Deny("shop purchase limit")
		}
		if row.B("single_buy_limit") && entry.Count != 1 {
			return nil, Deny("single purchase required")
		}
		// No cfg556 Shop row enables buy_add. Refuse unfamiliar pricing.
		if row.B("buy_add") || row.N("cost_count") < 0 || row.N("cost_count") > 9007199254740991/entry.Count {
			return nil, Deny("shop price overflow")
		}
		cost := row.N("cost_count") * entry.Count
		if row.N("cost_item") == 0 {
			cost = 0
		}
		if row.N("count") < 1 || row.N("count") > 9007199254740991/entry.Count {
			return nil, Deny("invalid shop reward")
		}
		if err := Spend(r, row.N("cost_item"), cost); err != nil {
			return nil, err
		}
		a := NewAward()
		if err := e.Grant(r, a, row.N("item"), row.N("count")*entry.Count); err != nil {
			return nil, err
		}
		if useNow && item.N("effect") != 0 {
			var err error
			a, err = e.UseItem(r, row.N("item"), row.N("count")*entry.Count, nil, nil)
			if err != nil {
				return nil, err
			}
		}
		r.Set(Key(1018, entry.ID), bought+entry.Count)
		result = append(result, a)
	}
	return result, nil
}
