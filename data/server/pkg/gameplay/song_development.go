package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) songRequire(r *storage.Role, cons []any) error {
	for _, con := range cons {
		kind, args := Args(con)
		value, handled, err := e.SongValue(r, kind, args)
		if err != nil {
			return err
		}
		if !handled {
			if err := e.Require(r, con, 0); err != nil {
				return err
			}
			continue
		}
		target := int64(1)
		if e.Config.Get("Con", kind)["ret"] != "bool" && len(args) > 0 {
			target = gameconfig.Number(args[0])
		}
		if value < target {
			return Deny("song progression condition not satisfied")
		}
	}
	return nil
}
func songCounter(r *storage.Role, key, delta int64) error {
	old := Get(r, key)
	if delta < 0 || old < 0 || old > songSafeMax-delta {
		return Deny("song counter overflow")
	}
	r.Set(key, old+delta)
	return nil
}
func (e *Engine) songSpendMoney(r *storage.Role, id, cost int64, reserve bool) error {
	if id <= 0 || cost < 0 || cost > songSafeMax {
		return Deny("invalid song progression cost")
	}
	if reserve && id == e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM") {
		wealth := Get(r, Key(13005, id))
		for _, goods := range e.Config.Tables["SongGoodsBase"] {
			count, price := Get(r, Key(13005, goods.N("tid"))), goods.N("base_price")
			if count < 0 || price < 0 || (price > 0 && count > songSafeMax/price) || wealth > songSafeMax-count*price {
				return Deny("song asset value overflow")
			}
			wealth += count * price
		}
		if wealth-cost < e.Config.Get("SongTitleLv", Get(r, 21164)).N("guarantee_money") {
			return Deny("song minimum trade capital required")
		}
	}
	return Spend(r, id, cost)
}

// Plan on independent flat attribute/state maps so a refused multi-level
// request cannot leave a partial level-up even for an in-process caller.
func (e *Engine) SongDevelopment(r *storage.Role, op string, args gameconfig.Row) (any, error) {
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
	out, err := e.songDevelopment(&copyRole, op, args)
	if err != nil {
		return nil, err
	}
	*r = copyRole
	return out, nil
}
func (e *Engine) songDevelopment(r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil, Deny("song dynasty locked")
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	// Remote changes during an unfinished journey need rate settlement and are
	// left explicitly unsupported until the actual travel batch is implemented.
	if Get(r, 6164) > 0 || Get(r, 54164) > 0 {
		return nil, Deny("song progression while travelling not implemented")
	}
	id := args.N("tid")
	var out any = map[string]any{}
	switch op {
	case "unlockArea":
		row := e.Config.Get("SongArea", id)
		if row == nil || Get(r, Key(7164, id)) > 0 {
			return nil, Deny("song area unavailable or already unlocked")
		}
		if err := e.songRequire(r, row.A("unlock_con")); err != nil {
			return nil, err
		}
		r.Set(Key(7164, id), 1)
	case "upgradeArea":
		if e.Config.Get("SongArea", id) == nil || Get(r, Key(7164, id)) == 0 {
			return nil, Deny("song area locked")
		}
		level := Get(r, Key(32164, id))
		row := e.songRow("SongAreaLv", "area", id, level)
		if row == nil || e.songRow("SongAreaLv", "area", id, level+1) == nil {
			return nil, Deny("song area maximum level")
		}
		if err := e.songRequire(r, row.A("upgrade_con")); err != nil {
			return nil, err
		}
		r.Set(Key(32164, id), level+1)
	case "upgradeTitle":
		level := Get(r, 21164)
		row := e.Config.Get("SongTitleLv", level)
		if row == nil || e.Config.Get("SongTitleLv", level+1) == nil {
			return nil, Deny("song title maximum level")
		}
		if err := e.songRequire(r, row.A("upgrade_con")); err != nil {
			return nil, err
		}
		r.Set(21164, level+1)
	case "invest":
		city := e.Config.Get("SongCity", id)
		count := args.N("value")
		if city == nil || count < 1 || count > 100 || Get(r, Key(73164, id)) == 0 {
			return nil, Deny("song investment city or count unavailable")
		}
		if Get(r, Key(2004, 5915)) == 0 && Get(r, 2164) != id {
			return nil, Deny("song investment requires visiting the city")
		}
		level := Get(r, Key(9164, id))
		area := e.songRow("SongAreaLv", "area", city.N("area"), Get(r, Key(32164, city.N("area"))))
		if level < 0 || level > area.N("invest_max_lv")-count {
			return nil, Deny("song area investment level limit")
		}
		var cost int64
		for step := int64(0); step < count; step++ {
			row := e.songRow("SongCityInvest", "type", city.N("type"), level+step)
			if row == nil || row.N("cost_count") <= 0 || e.songRow("SongCityInvest", "type", city.N("type"), level+step+1) == nil || cost > songSafeMax-row.N("cost_count") {
				return nil, Deny("song investment maximum level")
			}
			if err := e.songRequire(r, row.A("upgrade_con")); err != nil {
				return nil, err
			}
			cost += row.N("cost_count")
			r.Set(Key(9164, id), level+step+1)
		}
		if err := e.songSpendMoney(r, e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM"), cost, true); err != nil {
			return nil, err
		}
		if err := songCounter(r, 25164, cost); err != nil {
			return nil, err
		}
		if err := songCounter(r, 49164, count); err != nil {
			return nil, err
		}
	case "upgradeCar":
		if Get(r, Key(2004, 5909)) == 0 {
			return nil, Deny("song car station locked")
		}
		level := Get(r, 14164)
		row := e.Config.Get("SongCarLv", level)
		if row == nil || e.Config.Get("SongCarLv", level+1) == nil {
			return nil, Deny("song car maximum level")
		}
		if Get(r, Key(2004, 5916)) == 0 && len(row.A("upgrade_city")) > 0 {
			allowed := false
			for _, raw := range row.A("upgrade_city") {
				allowed = allowed || gameconfig.Number(raw) == Get(r, 2164)
			}
			if !allowed {
				return nil, Deny("song car upgrade city required")
			}
		}
		if err := e.songRequire(r, row.A("upgrade_con")); err != nil {
			return nil, err
		}
		if err := e.songSpendMoney(r, row.N("cost_item"), row.N("cost_count"), true); err != nil {
			return nil, err
		}
		if err := songCounter(r, 23164, row.N("cost_count")); err != nil {
			return nil, err
		}
		r.Set(14164, level+1)
	case "upgradeCarPart":
		if Get(r, Key(2004, 5909)) == 0 || e.Config.Get("SongCarPart", id) == nil {
			return nil, Deny("song car part locked or unknown")
		}
		level := Get(r, Key(15164, id))
		row := e.songRow("SongCarPartLv", "part", id, level)
		car := e.Config.Get("SongCarLv", Get(r, 14164))
		city := e.Config.Get("SongCity", Get(r, 2164))
		if row == nil || e.songRow("SongCarPartLv", "part", id, level+1) == nil || level >= car.N("part_max_lv") {
			return nil, Deny("song car part level cap")
		}
		if Get(r, Key(2004, 5916)) == 0 && (city == nil || Get(r, Key(73164, city.N("tid"))) == 0 || level >= city.N("part_max_lv")) {
			return nil, Deny("song car part station limit")
		}
		if err := e.songRequire(r, row.A("upgrade_con")); err != nil {
			return nil, err
		}
		if err := e.songSpendMoney(r, row.N("cost_item"), row.N("cost_count"), true); err != nil {
			return nil, err
		}
		if err := songCounter(r, 24164, row.N("cost_count")); err != nil {
			return nil, err
		}
		r.Set(Key(15164, id), level+1)
	case "repairCar":
		if Get(r, Key(2004, 5909)) == 0 {
			return nil, Deny("song car station locked")
		}
		count := args.N("count")
		occupied := Get(r, 12164)
		if count < 1 || count > occupied {
			return nil, Deny("song repair amount exceeds actual damage")
		}
		car := e.Config.Get("SongCarLv", Get(r, 14164))
		stats, err := e.SongCarAttributes(r)
		if err != nil {
			return nil, err
		}
		if car == nil || car.N("repair_cost_count") < 0 || car.N("repair_fixed_cost_count") < 0 || count > (songSafeMax-car.N("repair_fixed_cost_count"))/max(1, car.N("repair_cost_count")) || stats.RepairReduction < 0 || stats.RepairReduction > 1000 {
			return nil, Deny("song repair configuration or reduction unavailable")
		}
		base := car.N("repair_fixed_cost_count") + count*car.N("repair_cost_count")
		if base > songSafeMax/max(1, 1000-stats.RepairReduction) {
			return nil, Deny("song repair cost overflow")
		}
		cost := base * (1000 - stats.RepairReduction) / 1000
		debt, err := e.songRepairPayment(r, car.N("repair_cost"), cost, car.N("repair_fixed_cost_count")*(1000-stats.RepairReduction)/1000, count, occupied)
		if err != nil {
			return nil, err
		}
		r.Set(12164, occupied-count)
		if err := songCounter(r, 46164, 1); err != nil {
			return nil, err
		}
		out = debt
	default:
		return nil, Deny("song development operation not implemented")
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	return out, nil
}
