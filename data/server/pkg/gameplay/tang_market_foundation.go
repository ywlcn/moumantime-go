package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) tangMarketLevel(table string, build, level int64) gameconfig.Row {
	for _, row := range e.Config.Tables[table] {
		if row.N("build") == build && row.N("lv") == level {
			return row
		}
	}
	return nil
}
func (e *Engine) TangMarketValue(r *storage.Role, kind int64, args []any) (int64, bool, error) {
	arg := func(i int) int64 {
		if i < len(args) {
			return gameconfig.Number(args[i])
		}
		return 0
	}
	switch kind {
	case 278:
		// Native condition: available market's current day minus unlock_day_index.
		// Missing historical indices must not look like thousands of open days.
		opened := Get(r, 30135)
		if Get(r, Key(2004, 3150)) == 0 || opened <= 0 {
			return 0, true, nil
		}
		return max(int64(0), (e.Sec()+28800)/86400-opened), true, nil
	case 202:
		return Get(r, Key(1135, arg(1))), true, nil
	case 203:
		people, _, err := e.tangMarketRates(r, arg(1))
		return people, true, err
	case 204:
		return Get(r, 25135), true, nil
	case 205:
		var count int64
		for _, p := range e.Config.Tables["TangMarketAppoint"] {
			if Get(r, Key(33135, p.N("tid"))) > 0 {
				count++
			}
		}
		return count, true, nil
	case 206:
		return Get(r, 18135), true, nil
	case 207:
		return Get(r, 16023), true, nil
	case 208:
		var sum int64
		for _, b := range e.Config.Tables["TangMarket"] {
			sum += Get(r, Key(1135, b.N("tid")))
		}
		return sum, true, nil
	}
	return 0, false, nil
}
func (e *Engine) TangMarketEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil
	}
	for _, b := range e.Config.Tables["TangMarket"] {
		id, level := b.N("tid"), Get(r, Key(1135, b.N("tid")))
		if level <= 0 {
			continue
		}
		build := e.tangMarketLevel("TangMarketBuildLv", id, level)
		pub := e.tangMarketLevel("TangMarketPublicizeLv", id, Get(r, Key(2135, id)))
		train := e.tangMarketLevel("TangMarketTrainLv", id, Get(r, Key(3135, id)))
		if build == nil || pub == nil || train == nil {
			return Deny("tang market level configuration unavailable")
		}
		for _, v := range [][3]int64{{6104, id, build.N("sing_money")}, {6100, id, pub.N("people_hour")}, {6106, id, train.N("profit_ratio_hour")}} {
			if err := apply(v[0], v[1], v[2]); err != nil {
				return err
			}
		}
		for _, part := range e.Config.Tables["TangMarketPart"] {
			if part.N("build") == id && level >= part.N("unlock_lv") {
				if err := apply(6106, id, part.N("add_profit")); err != nil {
					return err
				}
			}
		}
		art := map[int64]bool{}
		for _, pos := range e.Config.Tables["TangMarketAppoint"] {
			if pos.N("market") != id {
				continue
			}
			mate := Get(r, Key(33135, pos.N("tid")))
			if mate <= 0 {
				continue
			}
			if Get(r, Key(1023, mate)) == 0 {
				return Deny("tang market appointed mate not owned")
			}
			for _, a := range e.Config.Get("Mate", mate).A("art_skill") {
				art[gameconfig.Number(a)] = true
			}
		}
		var matches int64
		for _, a := range b.A("link_art_skills") {
			if art[gameconfig.Number(a)] {
				matches++
			}
		}
		if err := apply(6106, id, matches*e.Config.Constants.N("TANG_MARKET_ART_ADD_BUILD")); err != nil {
			return err
		}
	}
	star := e.Config.Get("TangMarketStar", Get(r, 27135))
	if star == nil {
		return Deny("tang market star unavailable")
	}
	if len(star.A("skill")) != len(star.A("skill_lv")) {
		return Deny("tang market star skills mismatch")
	}
	for i, raw := range star.A("skill") {
		id := gameconfig.Number(raw)
		level := gameconfig.Number(star.A("skill_lv")[i])
		if level <= 0 {
			continue
		}
		row := e.Config.Get("Skill", id)
		if row == nil {
			return Deny("tang market star skill unavailable")
		}
		value, err := e.SkillValue(id, level)
		if err != nil {
			return err
		}
		if err = apply(row.N("effect"), row.N("effect_arg"), value); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) TangMarketPower(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 3150)) == 0 {
		return 0, nil
	}
	total := e.Config.Get("TangMarketStar", Get(r, 27135)).N("power")
	for _, b := range e.Config.Tables["TangMarket"] {
		id := b.N("tid")
		if Get(r, Key(1135, id)) == 0 {
			continue
		}
		for _, x := range []struct {
			table string
			key   int64
		}{{"TangMarketBuildLv", 1135}, {"TangMarketPublicizeLv", 2135}, {"TangMarketTrainLv", 3135}} {
			row := e.tangMarketLevel(x.table, id, Get(r, Key(x.key, id)))
			if row == nil || row.N("add_power") < 0 || total > songSafeMax-row.N("add_power") {
				return 0, Deny("invalid tang market power")
			}
			total += row.N("add_power")
		}
	}
	return total, nil
}
func (e *Engine) tangMarketRates(r *storage.Role, id int64) (int64, int64, error) {
	if Get(r, Key(1135, id)) == 0 {
		return 0, 0, nil
	}
	effects := map[int64]int64{}
	if err := e.companionEffects(r, func(effect, arg, value int64) error {
		if effect < 6100 || effect > 6109 {
			return nil
		}
		if arg != 0 && arg != id {
			return nil
		}
		if value < 0 || effects[effect] > songSafeMax-value {
			return Deny("invalid tang market effect")
		}
		effects[effect] += value
		return nil
	}); err != nil {
		return 0, 0, err
	}
	return tangMarketEffectRates(effects)
}

// Native Props 2453/2459 have trunc=0. Keep their fractional values until
// MTangMarket.getProfitPerHour applies its single final Math.floor.
func tangMarketEffectRates(effects map[int64]int64) (int64, int64, error) {
	people := float64(effects[6100]) * (1000 + float64(effects[6101])) / 1000
	price := float64(effects[6104]) * (1000 + float64(effects[6105])) / 1000
	money := math.Floor(price * people * (1 + float64(effects[6106]+effects[6108])/1000) * (1 + float64(effects[6109])/1000))
	if math.IsNaN(money) || math.IsInf(money, 0) || money < 0 || money > float64(songSafeMax) || people < 0 || people > float64(songSafeMax) {
		return 0, 0, Deny("tang market rate overflow")
	}
	return int64(people), int64(money), nil
}
func (e *Engine) TangMarketRefresh(r *storage.Role) error {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil
	}
	if len(e.Config.Tables["TangMarket"]) == 0 {
		return Deny("tang market tables unavailable")
	}
	day := (e.Sec() + 8*3600) / 86400
	previous := state(r)["tang:day"]
	if previous == 0 {
		state(r)["tang:day"] = day
	}
	if previous > 0 && day > previous {
		r.Set(38135, Get(r, 8135))
		r.Set(39135, Get(r, 6135)+Get(r, 7135))
		for _, key := range []int64{6135, 7135, 8135, 9135} {
			r.Set(key, 0)
		}
		state(r)["tang:day"] = day
	}
	for _, b := range e.Config.Tables["TangMarket"] {
		id := b.N("tid")
		lv := Get(r, Key(1135, id))
		r.Set(Key(32135, id), lv > 0)
		if lv > 0 {
			if Get(r, Key(2135, id)) == 0 {
				r.Set(Key(2135, id), 1)
			}
			if Get(r, Key(3135, id)) == 0 {
				r.Set(Key(3135, id), 1)
			}
			if state(r)[fmt.Sprintf("tang:clock:%d", id)] == 0 {
				state(r)[fmt.Sprintf("tang:clock:%d", id)] = e.Sec()
				r.Set(Key(22135, id), e.Sec())
				r.Set(Key(23135, id), e.Sec())
			}
		}
	}
	power, err := e.TangMarketPower(r)
	if err != nil {
		return err
	}
	r.Set(5135, power)
	if err := e.TangMarketExtensionRefresh(r); err != nil {
		return err
	}
	return e.TangMarketTasksRefresh(r)
}

// Sync runs before and after every real mutation, so changes to a mate or
// another skill source cannot retroactively reprice pending market income.
func (e *Engine) TangMarketSync(r *storage.Role) error {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil
	}
	return e.tangMarketAccrue(r)
}

// Accrual retains fractional hourly units between repeated refreshes and
// respects the same 72-hour capacity across upgrades, not per request.
func (e *Engine) tangMarketAccrue(r *storage.Role) error {
	if err := e.TangMarketRefresh(r); err != nil {
		return err
	}
	cap := e.Config.Constants.N("TANG_MARKET_PROFIT_MAX_SECOND")
	if cap <= 0 {
		return Deny("tang market capacity unavailable")
	}
	for _, b := range e.Config.Tables["TangMarket"] {
		id := b.N("tid")
		if Get(r, Key(1135, id)) == 0 {
			continue
		}
		clockKey := fmt.Sprintf("tang:clock:%d", id)
		last := state(r)[clockKey]
		now := e.Sec()
		if now <= last {
			continue
		}
		elapsed := min(now-last, max(int64(0), cap-state(r)[fmt.Sprintf("tang:pending-seconds:%d", id)]))
		people, money, err := e.tangMarketRates(r, id)
		if err != nil {
			return err
		}
		for _, v := range [][2]int64{{16135, money}, {24135, people}} {
			key := fmt.Sprintf("tang:remainder:%d:%d", v[0], id)
			product, err := songFloorProduct(v[1], elapsed, 1)
			if err != nil || product > songSafeMax-state(r)[key] {
				return Deny("tang market accrual overflow")
			}
			n := product + state(r)[key]
			if err = songCounter(r, Key(v[0], id), n/3600); err != nil {
				return err
			}
			state(r)[key] = n % 3600
		}
		state(r)[fmt.Sprintf("tang:pending-seconds:%d", id)] += elapsed
		state(r)[clockKey] = now
	}
	return e.tangMateAccrue(r)
}

type TangMarketSettlement struct {
	Money       int64                `json:"money" msgpack:"money"`
	People      int64                `json:"people" msgpack:"people"`
	MateInfoL   []TangMateSettlement `json:"mateInfoL" msgpack:"mateInfoL"`
	MarketInfoL []any                `json:"marketInfoL" msgpack:"marketInfoL"`
}

func (e *Engine) TangMarketFoundation(r *storage.Role, op string, id int64) (any, error) {
	copyRole := songAutoClone(r)
	out, err := e.tangMarketFoundation(copyRole, op, id)
	if err != nil {
		return nil, err
	}
	*r = *copyRole
	return out, nil
}
func (e *Engine) tangMarketFoundation(r *storage.Role, op string, id int64) (any, error) {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil, Deny("tang market locked")
	}
	if err := e.tangMarketAccrue(r); err != nil {
		return nil, err
	}
	if op == "preSettle" {
		return map[string]any{}, nil
	}
	if op == "guideSettle" {
		if Get(r, 28135) != 0 {
			return nil, Deny("tang market guide already settled")
		}
		market, mate := e.Config.Constants.N("TANG_MARKET_GUIDE_GIFT_MARKET"), e.Config.Constants.N("TANG_MARKET_GUIDE_GIFT_MATE")
		pos := e.Config.Get("TangMarketAppoint", Get(r, Key(34135, mate)))
		if Get(r, Key(1135, market)) == 0 || Get(r, Key(1023, mate)) == 0 || pos == nil || pos.N("market") != market {
			return nil, Deny("tang market guide needs actual building and appointed mate")
		}
		money, exp := e.Config.Constants.N("TANG_MARKET_GUIDE_GIFT_MONEY"), e.Config.Constants.N("TANG_MARKET_GUIDE_GIFT_EXP")
		if money <= 0 || exp <= 0 {
			return nil, Deny("tang market guide reward unavailable")
		}
		if err := songCounter(r, Key(16135, market), money); err != nil {
			return nil, err
		}
		if err := songCounter(r, Key(15135, mate), exp); err != nil {
			return nil, err
		}
		r.Set(28135, true)
		return map[string]any{}, nil
	}
	if op == "settle" || op == "settleAppoint" {
		out := &TangMarketSettlement{MateInfoL: []TangMateSettlement{}, MarketInfoL: []any{}}
		if err := e.tangMateSettle(r, out); err != nil {
			return nil, err
		}
		for _, b := range e.Config.Tables["TangMarket"] {
			id := b.N("tid")
			money, people := Get(r, Key(16135, id)), Get(r, Key(24135, id))
			if money < 0 || people < 0 || out.Money > songSafeMax-money || out.People > songSafeMax-people {
				return nil, Deny("tang settlement overflow")
			}
			out.Money += money
			out.People += people
			if money > 0 || people > 0 {
				out.MarketInfoL = append(out.MarketInfoL, map[string]any{"tid": id, "money": money, "people": people, "time": state(r)[fmt.Sprintf("tang:pending-seconds:%d", id)]})
			}
			r.Set(Key(16135, id), 0)
			r.Set(Key(24135, id), 0)
			if Get(r, Key(1135, id)) > 0 {
				r.Set(Key(22135, id), e.Sec())
				r.Set(Key(23135, id), e.Sec())
				state(r)[fmt.Sprintf("tang:pending-seconds:%d", id)] = 0
			}
		}
		if out.Money > 0 {
			if err := e.Grant(r, NewAward(), 110245, out.Money); err != nil {
				return nil, err
			}
			if err := songCounter(r, 31135, 1); err != nil {
				return nil, err
			}
		}
		if err := songCounter(r, 6135, out.People); err != nil {
			return nil, err
		}
		if err := songCounter(r, 8135, out.Money); err != nil {
			return nil, err
		}
		// XP-only and people-only receipts are real hand settlements too.
		// Automatic appointment settlement must not reset the hand-settle red dot.
		if op == "settle" && (out.Money > 0 || out.People > 0 || len(out.MateInfoL) > 0) {
			if err := songCounter(r, 25135, 1); err != nil {
				return nil, err
			}
			r.Set(26135, e.Sec())
		}
		return out, nil
	}
	if op == "upgradeStar" {
		lv := Get(r, 27135)
		row := e.Config.Get("TangMarketStar", lv)
		if row == nil || e.Config.Get("TangMarketStar", lv+1) == nil {
			return nil, Deny("tang market star limit")
		}
		for _, con := range row.A("cons") {
			if err := e.Require(r, con, 0); err != nil {
				return nil, err
			}
		}
		r.Set(27135, lv+1)
		return map[string]any{}, e.TangMarketRefresh(r)
	}
	b := e.Config.Get("TangMarket", id)
	if b == nil {
		return nil, Deny("unknown tang market building")
	}
	table, key := "TangMarketBuildLv", int64(1135)
	switch op {
	case "upgradeBuild":
	case "upgradePublicize":
		table, key = "TangMarketPublicizeLv", 2135
	case "upgradeTrain":
		table, key = "TangMarketTrainLv", 3135
	default:
		return nil, Deny("unknown tang market development")
	}
	lv := Get(r, Key(key, id))
	if Get(r, Key(1135, id)) == 0 {
		if op != "upgradeBuild" {
			return nil, Deny("tang market building locked")
		}
		if err := e.Require(r, b["unlock_con"], 0); err != nil {
			return nil, err
		}
		if b.N("build_cost_count") > 0 {
			if err := Spend(r, b.N("build_cost_item"), b.N("build_cost_count")); err != nil {
				return nil, err
			}
		}
		r.Set(Key(1135, id), 1)
	} else {
		current := e.tangMarketLevel(table, id, lv)
		if current == nil || e.tangMarketLevel(table, id, lv+1) == nil {
			return nil, Deny("tang market level limit")
		}
		if err := e.Require(r, current["con"], 0); err != nil {
			return nil, err
		}
		if err := Spend(r, current.N("cost_item"), current.N("cost_count")); err != nil {
			return nil, err
		}
		r.Set(Key(key, id), lv+1)
	}
	return map[string]any{}, e.TangMarketRefresh(r)
}
