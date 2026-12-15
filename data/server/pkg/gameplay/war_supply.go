package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) WarSupply(r *storage.Role, op string, count int64) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || count < 1 || count > 9007199254740991 {
		return nil, Deny("war supply unavailable")
	}
	if err := e.WarFoundationSync(r); err != nil {
		return nil, err
	}
	switch op {
	case "exchangeFood":
		items, counts := e.Config.Constants.A("WAR_EXCHANGE_ITEM"), e.Config.Constants.A("WAR_EXCHANGE_COUNT")
		if len(items) != 2 || len(counts) != 2 {
			return nil, Deny("war exchange config missing")
		}
		source, target := gameconfig.Number(items[0]), gameconfig.Number(items[1])
		cost, gain := gameconfig.Number(counts[0]), gameconfig.Number(counts[1])
		if source <= 0 || target <= 0 || source == target || cost <= 0 || gain <= 0 || count > 9007199254740991/cost || count > 9007199254740991/gain {
			return nil, Deny("invalid war exchange range")
		}
		if err := Spend(r, source, cost*count); err != nil {
			return nil, err
		}
		award := NewAward()
		if err := e.Grant(r, award, target, gain*count); err != nil {
			return nil, err
		}
		return award, nil
	case "produceAccelerate":
		// Exact native ItemUse.tid is 110389; WAR_FOOD_ITEM is a different asset.
		item := e.Config.Get("Item", 110389)
		gain := e.Config.Constants.N("WAR_FOOD_GRANT")
		if item == nil || gain <= 0 || count > 9007199254740991/gain || (item.N("batch_use_limit") > 0 && count > item.N("batch_use_limit")) {
			return nil, Deny("invalid reserve acceleration count")
		}
		extra := Get(r, 79041)
		if extra < 0 || extra > 9007199254740991-count*gain {
			return nil, Deny("reserve capacity overflow")
		}
		if err := Spend(r, 110389, count); err != nil {
			return nil, err
		}
		r.Set(79041, extra+count*gain)
		// This grants troops, not an inventory item. Native showAward(null) is a
		// supported no-op; Changed updates WarDt and the actual reserve UI.
		return nil, nil
	}
	return nil, Deny("unknown war supply operation")
}
