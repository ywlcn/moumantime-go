package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Verified with the original tb.EgyptBuildLv.getTIDListByBuild index.
var egyptLevelStart = map[int64]int64{801: 1, 802: 8001, 803: 10001, 804: 12001, 805: 14001, 806: 16001, 807: 18001, 808: 20001, 809: 2001, 810: 4001, 811: 6001}

func (e *Engine) EgyptLevel(build, level int64) gameconfig.Row {
	start, ok := egyptLevelStart[build]
	if !ok || level < 1 || level > 2000 {
		return nil
	}
	row := e.Config.Get("EgyptBuildLv", start+level-1)
	if row.N("lv") != level {
		return nil
	}
	return row
}

func (e *Engine) EgyptValue(r *storage.Role, kind int64, args []any) (int64, bool, error) {
	if value, handled, err := e.EgyptMissionCondition(r, kind, args); handled {
		return value, handled, err
	}
	arg := func(i int) int64 {
		if i < len(args) {
			return gameconfig.Number(args[i])
		}
		return 0
	}
	flag := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}
	base := int64(0)
	switch kind {
	case 279:
		if Get(r, Key(2004, 2040)) == 0 {
			return 0, true, nil
		}
		return max(0, (e.Sec()+28800)/86400-Get(r, 34113)), true, nil
	case 215, 296, 297:
		var total int64
		for _, b := range e.Config.Tables["EgyptBuild"] {
			if kind == 215 || kind == 296 && b.N("type") == 102 || kind == 297 && b.N("type") == 103 {
				total += Get(r, Key(20113, b.N("tid")))
			}
		}
		return total, true, nil
	case 92:
		return Get(r, 33113), true, nil
	case 93:
		return Get(r, Key(38113, 801)), true, nil
	case 94:
		return Get(r, Key(36113, arg(1))), true, nil
	case 95:
		row := e.Config.Get("EgyptSoldierType", arg(1))
		return Get(r, Key(38113, row.N("build"))), true, nil
	case 96:
		return flag(Get(r, Key(20113, arg(0))) > 0), true, nil
	case 97:
		return Get(r, Key(20113, arg(1))), true, nil
	case 98:
		return flag(Get(r, Key(9113, arg(0))) > 0), true, nil
	case 99:
		base = 6113
	case 100:
		return Get(r, 14113), true, nil
	case 102:
		return Get(r, Key(7113, arg(1))), true, nil
	case 103:
		return Get(r, Key(13113, arg(1))), true, nil
	case 104:
		var count int64
		for _, row := range e.Config.Tables["EgyptTech"] {
			if Get(r, Key(9113, row.N("tid"))) > 0 {
				count++
			}
		}
		return count, true, nil
	case 105:
		return max(0, Get(r, 10113)-1), true, nil
	case 107:
		return Get(r, 25113), true, nil
	case 108:
		return flag(Get(r, 1113) >= arg(0)), true, nil
	default:
		return 0, false, nil
	}
	var total int64
	for key := range r.Attributes {
		var id int64
		if _, err := fmt.Sscan(key, &id); err == nil && id >= 100000 && id%100000 == base {
			total += Get(r, id)
		}
	}
	return total, true, nil
}

func (e *Engine) requireEgypt(r *storage.Role) error {
	if Get(r, Key(2004, 2040)) == 0 {
		return Deny("Egypt module locked")
	}
	return e.EgyptSync(r)
}

func (e *Engine) EgyptSync(r *storage.Role) error {
	if Get(r, Key(2004, 2040)) == 0 {
		return nil
	}
	if r.State == nil {
		r.State = map[string]int64{}
	}
	r.Set(Key(3096, 4), e.egyptMissionAutoActive(r, 4))
	if Get(r, 1113) == 0 {
		r.Set(1113, 201)
		r.Set(10113, 1)
		r.Set(34113, (e.Sec()+28800)/86400)
	}
	if err := e.egyptSettleProduction(r); err != nil {
		return err
	}
	if err := e.egyptAutoSummonSync(r); err != nil {
		return err
	}
	var buildPower, techPower, worth int64
	for _, b := range e.Config.Tables["EgyptBuild"] {
		id := b.N("tid")
		lv := Get(r, Key(20113, id))
		row := e.EgyptLevel(id, lv)
		if row != nil {
			buildPower += row.N("lv_power")
		}
		if lv > 0 {
			stats, err := e.EgyptProps(r, id)
			if err != nil {
				return err
			}
			for _, p := range []int64{415, 417, 419} {
				if prop := e.Config.Get("Prop", p); prop.N("dt") > 0 {
					r.Set(Key(prop.N("dt"), id), stats[p])
				}
			}
			r.Set(Key(27113, id), stats[415])
			if b.N("type") == 102 {
				v := int64(math.Floor(stats[415] * float64(e.Config.Get("ProdShow", b.N("res_tid")).N("prod_worth")) / 1000))
				worth += v
				r.Set(Key(70099, id), v)
			}
		}
	}
	for _, tech := range e.Config.Tables["EgyptTech"] {
		if Get(r, Key(9113, tech.N("tid"))) > 0 {
			techPower += tech.N("power")
		}
	}
	var curve gameconfig.Row
	for _, row := range e.Config.Tables["ProdWorthPower"] {
		if row.N("need_value") <= worth && (curve == nil || row.N("need_value") > curve.N("need_value")) {
			curve = row
		}
	}
	prodPower := float64(0)
	if curve != nil && worth > 0 {
		prodPower = math.Pow(float64(worth), float64(curve.N("calc_value_n3"))/float64(curve.N("calc_value_n4"))) * float64(curve.N("calc_value_n1")) / float64(curve.N("calc_value_n2"))
	}
	if math.IsNaN(prodPower) || math.IsInf(prodPower, 0) || prodPower > 9e14 {
		return Deny("Egypt production power overflow")
	}
	r.Set(71099, worth)
	r.Set(75099, int64(math.Ceil(prodPower)))
	r.Set(72099, buildPower)
	r.Set(73099, techPower)
	var armyPower int64
	for _, kind := range e.Config.Tables["EgyptSoldierType"] {
		id := kind.N("tid")
		props, err := e.EgyptSoldierProps(r, id)
		if err != nil {
			return err
		}
		for _, p := range []int64{404, 407, 408, 2301} {
			if row := e.Config.Get("Prop", p); row.N("dt") > 0 {
				r.Set(Key(row.N("dt"), id), props[p])
			}
		}
		armyPower += int64(props[2301])
	}
	power := buildPower + techPower + int64(math.Ceil(prodPower)) + armyPower
	r.Set(74099, power)
	r.Set(3113, power)
	r.Set(54113, e.EgyptFreePeople(r))
	if err := e.egyptProjectTask(r); err != nil {
		return err
	}
	return e.EgyptMissionSync(r)
}

func (e *Engine) EgyptFreePeople(r *storage.Role) int64 {
	free := Get(r, Key(38113, 801))
	for _, b := range e.Config.Tables["EgyptBuild"] {
		if b.N("type") == 102 {
			free -= Get(r, Key(38113, b.N("tid")))
		}
	}
	return max(0, free)
}

func (e *Engine) EgyptChildMax(level int64) int64 {
	var n int64
	for _, row := range e.Config.Tables["EgyptChildCount"] {
		if row.N("tid") <= level {
			n += row.N("child_count")
		}
	}
	return n
}

func (e *Engine) EgyptWorkerMax(level, child int64) int64 {
	var n int64
	for _, row := range e.Config.Tables["EgyptChildCount"] {
		lv := row.N("tid")
		if lv > level {
			continue
		}
		if lv == level {
			if child > 0 {
				n += row.N("worker_count") * child
			}
		} else {
			child -= row.N("child_count")
			n += row.N("worker_count") * row.N("child_count")
		}
	}
	return n
}

func (e *Engine) egyptSpendArrays(r *storage.Role, items, counts []any, multiple int64) error {
	if len(items) != len(counts) || multiple < 1 {
		return Deny("invalid Egypt costs")
	}
	for i, item := range items {
		count := gameconfig.Number(counts[i])
		if count < 0 || count > 9000000000000000/multiple {
			return Deny("Egypt cost overflow")
		}
		if count > 0 {
			if err := Spend(r, gameconfig.Number(item), count*multiple); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) UnlockEgyptBuild(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	b := e.Config.Get("EgyptBuild", id)
	if b == nil {
		return Deny("unknown Egypt building")
	}
	if Get(r, Key(20113, id)) > 0 {
		return nil
	}
	if err := e.Require(r, b["unlock_con"], 0); err != nil {
		return err
	}
	if b.N("build_cost_count") > 0 {
		if err := Spend(r, b.N("build_cost_item"), b.N("build_cost_count")); err != nil {
			return err
		}
	}
	r.Set(Key(20113, id), 1)
	r.Set(Key(39113, id), true)
	return e.EgyptSync(r)
}

func (e *Engine) LevelEgyptBuild(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	b := e.Config.Get("EgyptBuild", id)
	lv := Get(r, Key(20113, id))
	row := e.EgyptLevel(id, lv)
	if b == nil || row == nil || e.EgyptLevel(id, lv+1) == nil {
		return Deny("Egypt building cannot upgrade")
	}
	if Get(r, 1113) < row.N("step_limit") {
		return Deny("Egypt age insufficient")
	}
	if b.N("type") == 102 && (Get(r, Key(21113, id)) < e.EgyptChildMax(lv) || Get(r, Key(38113, id)) < e.EgyptWorkerMax(lv+1, 0)) {
		return Deny("Egypt production workers and workshops incomplete")
	}
	counts := row.A("cost")
	items := b.A("lv_cost")
	if len(counts) > len(items) {
		return Deny("Egypt level costs missing")
	}
	fixed := make([]any, len(counts))
	for i, v := range counts {
		value := gameconfig.Number(v)
		if value > 0 {
			n, err := e.egyptFixedCost(r, 56, value)
			if err != nil {
				return err
			}
			value = max(1, n)
		}
		fixed[i] = value
	}
	if err := e.egyptSpendArrays(r, items[:len(fixed)], fixed, 1); err != nil {
		return err
	}
	r.Set(Key(20113, id), lv+1)
	r.Set(Key(21113, id), Get(r, Key(21113, id)))
	return e.EgyptSync(r)
}

func (e *Engine) LevelEgyptChild(r *storage.Role, id int64, all bool) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	b := e.Config.Get("EgyptBuild", id)
	lv := Get(r, Key(20113, id))
	row := e.EgyptLevel(id, lv)
	if b.N("type") != 102 || row == nil {
		return Deny("Egypt workshop locked")
	}
	count := e.EgyptChildMax(lv) - Get(r, Key(21113, id))
	if count <= 0 {
		return Deny("Egypt workshops already full")
	}
	if !all {
		count = 1
	}
	if err := e.egyptSpendArrays(r, row.A("child_cost_item"), row.A("child_cost_count"), count); err != nil {
		return err
	}
	r.Set(Key(21113, id), Get(r, Key(21113, id))+count)
	return e.EgyptSync(r)
}

func (e *Engine) AddEgyptWorker(r *storage.Role, id, count int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	b := e.Config.Get("EgyptBuild", id)
	lv := Get(r, Key(20113, id))
	current := Get(r, Key(38113, id))
	if b.N("type") != 102 || lv <= 0 || count == 0 || count > 1000000000 || count < -1000000000 {
		return Deny("invalid Egypt worker assignment")
	}
	capacity := e.EgyptWorkerMax(lv, Get(r, Key(21113, id)))
	if current+count < 0 || current+count > capacity || count > e.EgyptFreePeople(r) {
		return Deny("Egypt worker capacity exceeded")
	}
	r.Set(Key(38113, id), current+count)
	return e.EgyptSync(r)
}

func (e *Engine) UnlockEgyptTech(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptTech", id)
	if row == nil {
		return Deny("unknown Egypt technology")
	}
	if Get(r, Key(9113, id)) > 0 {
		return nil
	}
	if row.N("step") > Get(r, 1113) || row.N("pre") > 0 && Get(r, Key(9113, row.N("pre"))) == 0 {
		return Deny("Egypt technology prerequisites incomplete")
	}
	if row.N("event") != 0 {
		return Deny("unsupported Egypt technology event")
	}
	if err := e.validateEgyptSkills(row.A("skills"), row.A("skill_lvs")); err != nil {
		return err
	}
	if err := e.egyptSpendArrays(r, row.A("cost_item"), row.A("cost_count"), 1); err != nil {
		return err
	}
	r.Set(Key(9113, id), true)
	return e.EgyptSync(r)
}

func (e *Engine) CollectEgypt(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	if err := e.Grant(r, NewAward(), e.Config.Constants.N("EGYPT_COLLECT_ITEM"), e.Config.Constants.N("EGYPT_COLLECT_COUNT")); err != nil {
		return err
	}
	r.Set(25113, Get(r, 25113)+1)
	return e.egyptProjectTask(r)
}

func (e *Engine) egyptSettleProduction(r *storage.Role) error {
	now := e.Sec()
	last := r.State["egypt:production:at"]
	if last == 0 {
		r.State["egypt:production:at"] = now
		return nil
	}
	if now <= last {
		return nil
	}
	elapsed := min(now-last, 86400) // Explicit local offline cap; no unbounded offline grant.
	for _, b := range e.Config.Tables["EgyptBuild"] {
		id := b.N("tid")
		if b.N("type") != 102 || Get(r, Key(20113, id)) == 0 {
			continue
		}
		key := fmt.Sprintf("egypt:production:remainder:%d", id)
		amount := r.State[key]
		end := last + elapsed
		for start := last; start < end; {
			stop := end
			if until := Get(r, Key(1096, 4)); Get(r, Key(2096, 4)) == 0 && until > start && until < stop {
				stop = until
			}
			stats, err := e.EgyptPropsAt(r, id, start)
			if err != nil {
				return err
			}
			rate := math.Floor(stats[415] * 1000)
			if rate < 0 || rate > 9e12 || rate*float64(stop-start) > 9e15-float64(amount) {
				return Deny("Egypt production overflow")
			}
			amount += int64(rate) * (stop - start)
			start = stop
		}
		if amount/1000 > 0 {
			if err := e.Grant(r, NewAward(), b.N("res_tid"), amount/1000); err != nil {
				return err
			}
		}
		r.State[key] = amount % 1000
	}
	r.State["egypt:production:at"] = now
	return nil
}
