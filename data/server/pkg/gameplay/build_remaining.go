package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// BuildRemainingProductionEffects restores the client buildUtil electrical
// bonus and HomeLessTask reward from durable ownership and expiry, never stacks.
func (e *Engine) BuildRemainingProductionEffects(r *storage.Role, build, at int64, values map[int64]float64) {
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") == 13 && Get(r, Key(3020, b.N("tid"))) != 0 {
			values[9931] += float64(e.Config.Constants.N("BUILD_ELECTRICAL_EFFECT_VALUE"))
			break
		}
	}
	if e.Config.Get("Build", build).N("type") != 2 {
		return
	}
	if Get(r, Key(23020, build)) > 0 {
		values[202] += values[9931]
	}
	if Get(r, Key(1096, 7)) > at {
		values[202] += float64(e.Config.Get("HomeLessTask", Get(r, 17002)).N("value"))
	}
}

func (e *Engine) buildElectricalCapacity(r *storage.Role) (int64, error) {
	var capacity float64
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if b.N("type") != 13 || Get(r, Key(3020, id)) == 0 {
			continue
		}
		p, err := e.productionProps(r, id)
		if err != nil {
			return 0, err
		}
		if p[218] < 0 || p[218] > 9e14 {
			return 0, Deny("invalid electricity capacity")
		}
		r.Set(Key(91099, id), p[218])
		capacity += p[218]
	}
	if capacity > 9e14 || math.IsNaN(capacity) {
		return 0, Deny("electricity capacity overflow")
	}
	return int64(math.Floor(capacity)), nil
}

// SyncBuildRemaining recalculates the allocated load, using priority then tid
// as a deterministic local shedding policy when an upgrade outgrows capacity.
func (e *Engine) SyncBuildRemaining(r *storage.Role) error {
	r.Set(Key(3096, 7), Get(r, Key(2096, 7)) > 0 || Get(r, Key(1096, 7)) > e.Sec())
	capacity, err := e.buildElectricalCapacity(r)
	if err != nil {
		return err
	}
	type load struct{ id, cost, priority int64 }
	loads := []load{}
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if b.N("type") != 2 || Get(r, Key(23020, id)) <= 0 {
			continue
		}
		cost := e.BuildLevel(id, Get(r, Key(2020, id))).N("electrical")
		if Get(r, Key(3020, id)) == 0 || cost <= 0 {
			r.Set(Key(23020, id), 0)
			continue
		}
		loads = append(loads, load{id, cost, Get(r, Key(24020, id))})
	}
	sort.Slice(loads, func(i, j int) bool {
		if loads[i].priority != loads[j].priority {
			return loads[i].priority > loads[j].priority
		}
		return loads[i].id < loads[j].id
	})
	for _, l := range loads {
		if capacity >= l.cost {
			r.Set(Key(23020, l.id), l.cost)
			capacity -= l.cost
		} else {
			r.Set(Key(23020, l.id), 0)
		}
	}
	// Progress measures the number actually housed since today's trigger.
	trigger := Get(r, 20002)
	if trigger > 0 && Get(r, 16002) == 0 && (trigger+28800)/86400 == (e.Sec()+28800)/86400 {
		baseline := state(r)["build:homeless:housed"]
		housed := min(Get(r, 5002), Get(r, Key(13005, 100000)))
		r.Set(18002, max(Get(r, 18002), housed-baseline))
	}
	// Client peopleDt.value_count is min(population, housing). Hunt damage and
	// the hunt button both read that count. Publishing the homeless surplus
	// here left housed people at 0 whenever capacity exceeded population, so
	// the spawned animal could not be hunted and the story task stayed at 0/1.
	population := Get(r, Key(13005, 100000))
	housed := min(max(population, 0), max(Get(r, 5002), 0))
	r.Set(3002, housed)
	r.Set(1002, max(0, population-housed))
	return nil
}

func (e *Engine) SetBuildElectrical(r *storage.Role, id int64, priority bool) error {
	b := e.Config.Get("Build", id)
	if b == nil || b.N("type") != 2 || Get(r, Key(3020, id)) == 0 {
		return Deny("electricity building unavailable")
	}
	if err := e.Require(r, b["electrical_con"], 0); err != nil {
		return err
	}
	if e.BuildLevel(id, Get(r, Key(2020, id))).N("electrical") <= 0 {
		return Deny("building has no electric load")
	}
	if priority {
		// Turning an existing priority off remains possible after load shedding.
		if Get(r, Key(24020, id)) == 0 && Get(r, Key(23020, id)) == 0 {
			return Deny("building is not powered")
		}
		r.Set(Key(24020, id), Get(r, Key(24020, id)) == 0)
		return nil
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := e.SyncBuildRemaining(r); err != nil {
		return err
	}
	if Get(r, Key(23020, id)) > 0 {
		r.Set(Key(23020, id), 0)
		return nil
	}
	capacity, err := e.buildElectricalCapacity(r)
	if err != nil {
		return err
	}
	for _, row := range e.Config.Tables["Build"] {
		capacity -= Get(r, Key(23020, row.N("tid")))
	}
	cost := e.BuildLevel(id, Get(r, Key(2020, id))).N("electrical")
	if capacity < cost {
		return Deny("electricity capacity insufficient")
	}
	r.Set(Key(23020, id), cost)
	return nil
}

func (e *Engine) TriggerBuildHomeless(r *storage.Role) error {
	if Get(r, Key(2004, 6128)) == 0 {
		return Deny("homeless task locked")
	}
	now := e.Sec()
	day := (now + 28800) / 86400
	start := day*86400 - 28800 + e.Config.Constants.N("HOMELESS_TASK_TRIGGER_HOUR")*3600
	if now < start || now >= start+e.Config.Constants.N("HOMELESS_TASK_TIME") {
		return Deny("homeless task outside daily window")
	}
	if Get(r, 20002) > 0 && (Get(r, 20002)+28800)/86400 == day {
		return nil
	}
	// The client gives tier thresholds but no authoritative selection code.
	// Local simulation chooses the highest threshold reached by total population.
	population := Get(r, Key(13005, 100000))
	var task gameconfig.Row
	for _, row := range e.Config.Tables["HomeLessTask"] {
		if row.N("num") <= population && (task == nil || row.N("num") > task.N("num")) {
			task = row
		}
	}
	if task == nil || population <= Get(r, 5002) {
		return Deny("no eligible homeless population")
	}
	r.Set(17002, task.N("tid"))
	r.Set(20002, now)
	r.Set(16002, 0)
	r.Set(18002, 0)
	r.Set(19002, 0)
	state(r)["build:homeless:housed"] = min(Get(r, 5002), population)
	return nil
}

func (e *Engine) ClaimBuildHomeless(r *storage.Role) error {
	task := e.Config.Get("HomeLessTask", Get(r, 17002))
	now, trigger := e.Sec(), Get(r, 20002)
	if task == nil || trigger <= 0 || Get(r, Key(2004, 6128)) == 0 || (now+28800)/86400 != (trigger+28800)/86400 {
		return Deny("homeless task unavailable")
	}
	if Get(r, 19002) != 0 {
		return nil
	}
	dayStart := ((trigger+28800)/86400)*86400 - 28800
	if now >= dayStart+e.Config.Constants.N("HOMELESS_TASK_TRIGGER_HOUR")*3600+e.Config.Constants.N("HOMELESS_TASK_TIME") {
		return Deny("homeless task expired")
	}
	if err := e.SyncBuildRemaining(r); err != nil {
		return err
	}
	if Get(r, 18002) < task.N("goal") {
		return Deny("homeless task incomplete")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	end := now + task.N("duration")
	r.Set(19002, now)
	r.Set(16002, end)
	r.Set(Key(1096, 7), end)
	r.Set(Key(3096, 7), true)
	return nil
}

// One-key requests have no stable attempt ID. Each accepted request advances
// one or multiple levels; retries must first refresh the authoritative level.
func (e *Engine) BuildOneKey(r *storage.Role, id, multiple, mode int64, usePopulation bool) (map[string]int64, error) {
	b := e.Config.Get("Build", id)
	if b == nil || (b.N("type") != 2 && b.N("type") != 3 && b.N("type") != 4 && b.N("type") != 13) || Get(r, Key(3020, id)) == 0 || multiple < 1 || multiple > 50 || mode < 0 || mode > 2 {
		return nil, Deny("invalid one-key upgrade")
	}
	if usePopulation {
		return nil, Deny("population conversion is not configured")
	}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	before := map[string]int64{}
	for key, raw := range r.Attributes {
		attr, err := strconv.ParseInt(key, 10, 64)
		if err == nil && attr%100000 == 13005 {
			before[strconv.FormatInt(attr/100000, 10)] = gameconfig.Number(raw)
		}
	}
	cost := map[string]int64{}
	for n := int64(0); n < multiple; n++ {
		level := Get(r, Key(2020, id))
		row, next := e.BuildLevel(id, level), e.BuildLevel(id, level+1)
		if row == nil || next == nil || Get(r, 5001) < level+1 {
			return nil, Deny("building level limit")
		}
		if row.N("lvUp_build") > 0 && Get(r, Key(2020, row.N("lvUp_build"))) < row.N("lvUp_build_lv") {
			return nil, Deny("required building level missing")
		}
		if b.N("type") == 4 && row.N("arm_need_lv") > Get(r, Key(4021, b.N("arm"))) {
			return nil, Deny("army level required")
		}
		if b.N("type") == 2 {
			f := e.Factory(id)
			if f == nil {
				return nil, Deny("factory configuration missing")
			}
			count := max(0, row.N("factory_lv_limit")-Get(r, Key(27020, f.N("tid"))))
			if err := e.buildOneKeySpend(r, id, row.A("factory_cost_item"), row.A("factory_cost_count"), count, 37, mode, cost); err != nil {
				return nil, err
			}
			r.Set(Key(27020, f.N("tid")), Get(r, Key(27020, f.N("tid")))+count)
			if err := e.ProductionDerived(r); err != nil {
				return nil, err
			}
			add := min(max(0, Get(r, Key(12020, id))-Get(r, Key(4020, id))), Get(r, 24002))
			r.Set(Key(4020, id), Get(r, Key(4020, id))+max(0, add))
		}
		if err := e.buildOneKeySpend(r, id, b.A("lv_cost"), row.A("cost"), 1, 18, mode, cost); err != nil {
			return nil, err
		}
		r.Set(Key(2020, id), level+1)
		if err := e.SyncBuildRemaining(r); err != nil {
			return nil, err
		}
	}
	for id := range cost {
		tid, _ := strconv.ParseInt(id, 10, 64)
		net := before[id] - Get(r, Key(13005, tid))
		if net <= 0 {
			delete(cost, id)
		} else {
			cost[id] = net
		}
	}
	return cost, nil
}

func (e *Engine) buildOneKeySpend(r *storage.Role, build int64, items, counts []any, multiplier, fix, mode int64, cost map[string]int64) error {
	if len(items) != len(counts) || multiplier < 0 {
		return Deny("invalid one-key cost configuration")
	}
	for i, raw := range items {
		id, base := gameconfig.Number(raw), gameconfig.Number(counts[i])
		if base < 0 || base > 9007199254740991/max(1, multiplier) {
			return Deny("invalid building cost")
		}
		if base == 0 || multiplier == 0 {
			continue
		}
		p, err := e.productionPropsAtWithFix(r, build, e.Sec(), fix)
		if err != nil {
			return err
		}
		cut := p[-fix]
		if id != 110005 {
			cut += p[215]
		}
		n := max(1, int64(math.Floor(float64(base)*(1-cut/1000))))
		if n > 9007199254740991/max(1, multiplier) {
			return Deny("modified building cost overflow")
		}
		n *= multiplier
		if missing := n - Get(r, Key(13005, id)); missing > 0 {
			if err := e.buildOneKeySupply(r, id, missing, mode, cost); err != nil {
				return err
			}
		}
		if err := Spend(r, id, n); err != nil {
			return err
		}
		cost[strconv.FormatInt(id, 10)] += n
	}
	return nil
}

func (e *Engine) buildOneKeySupply(r *storage.Role, id, missing, mode int64, cost map[string]int64) error {
	if mode == 0 || id == 110005 || id == 100012 {
		return Deny("building resources insufficient")
	}
	if mode == 2 {
		var build int64
		for _, b := range e.Config.Tables["Build"] {
			if b.N("type") == 2 && b.N("res_tid") == id && Get(r, Key(3020, b.N("tid"))) != 0 {
				build = b.N("tid")
				break
			}
		}
		p, err := e.productionProps(r, build)
		if err != nil {
			return err
		}
		params := e.Config.Get("Item", 110178).A("effect_param")
		if build == 0 || len(params) == 0 || p[213] <= 0 {
			return Deny("work-card production unavailable")
		}
		yield := p[213] * float64(gameconfig.Number(params[0]))
		if yield <= 0 || math.IsNaN(yield) {
			return Deny("invalid work card yield")
		}
		// One card is one hour of production. Developed buildings produce more
		// than the inventory counter can hold, and a full hour can also be far
		// larger than the missing upgrade cost. Cover the upgrade, keep the
		// surplus when it fits, and never refuse the card because the hour
		// itself overflows.
		const maxCount = int64(9007199254740991)
		cards := int64(1)
		amount := missing
		if !math.IsInf(yield, 0) {
			cards = int64(math.Ceil(float64(missing) / yield))
			if cards < 1 || cards > maxCount {
				return Deny("work-card batch limit")
			}
			if yield <= float64(maxCount) && float64(cards) <= float64(maxCount)/yield {
				if full := int64(math.Floor(yield * float64(cards))); full >= missing {
					amount = full
				}
			}
		}
		room := maxCount - Get(r, Key(13005, id))
		if missing > room {
			return Deny("inventory overflow")
		}
		if amount > room {
			amount = room
		}
		if err := Spend(r, 110178, cards); err != nil {
			return err
		}
		if err := e.Grant(r, NewAward(), id, amount); err != nil {
			return err
		}
		cost["110178"] += cards
		return nil
	}
	// Mode 1 mirrors the UI's type-107 resource-box exchange.
	// Prefer the highest-yield pack the leader qualifies for. Wonder dual-costs
	// often need late resources whose shops unlock at high leader levels; fall
	// back to any matching pack so one-key diamond upgrades still settle.
	// Large amounts are Spend/Grant'd directly (ShopBuy caps Count at 1000).
	var best, fallback gameconfig.Row
	var bestYield, fallbackYield int64
	for _, shop := range e.Config.Tables["Shop"] {
		if shop.N("type") != 107 {
			continue
		}
		item := e.Config.Get("Item", shop.N("item"))
		if item == nil {
			continue
		}
		args := item.A("effect_param")
		if item.N("effect") != 8 || len(args) != 2 || gameconfig.Number(args[0]) != id || gameconfig.Number(args[1]) <= 0 || shop.N("cost_count") <= 0 || shop.N("count") != 1 {
			continue
		}
		yield := gameconfig.Number(args[1])
		if fallback == nil || yield > fallbackYield {
			fallback, fallbackYield = shop, yield
		}
		eligible := true
		for _, field := range []string{"condition", "ext_condition"} {
			if ok, err := e.Check(r, shop[field], 0); err != nil || !ok {
				eligible = false
				break
			}
		}
		if !eligible {
			continue
		}
		if best == nil || yield > bestYield {
			best, bestYield = shop, yield
		}
	}
	if best == nil {
		best, bestYield = fallback, fallbackYield
	}
	if best == nil || bestYield <= 0 {
		return Deny("resource exchange unavailable")
	}
	count := (missing + bestYield - 1) / bestYield
	if count < 1 || best.N("cost_count") > 9007199254740991/count {
		return Deny("resource exchange batch limit")
	}
	paid := count * best.N("cost_count")
	gained := count * bestYield
	if gained < missing || gained > 9007199254740991 {
		return Deny("resource exchange overflow")
	}
	if err := Spend(r, best.N("cost_item"), paid); err != nil {
		return err
	}
	if err := e.Grant(r, NewAward(), id, gained); err != nil {
		return err
	}
	bought := Get(r, Key(1018, best.N("tid")))
	if bought >= 0 && bought <= 9007199254740991-count {
		r.Set(Key(1018, best.N("tid")), bought+count)
	}
	cost[strconv.FormatInt(best.N("cost_item"), 10)] += paid
	return nil
}

// PublicBuildMirror contains only fields consumed by OtherLand; all owner-only
// inventory, appointment relationships and server metadata stay private.
func (e *Engine) PublicBuildMirror(r *storage.Role) (map[string]any, error) {
	if err := e.ProductionDerived(r); err != nil {
		return nil, err
	}
	buildings := []any{}
	for _, row := range e.Config.Tables["Build"] {
		id := row.N("tid")
		if Get(r, Key(3020, id)) == 0 {
			continue
		}
		buildings = append(buildings, map[string]any{"tid": id, "level": Get(r, Key(2020, id)), "res": Get(r, Key(7020, id)), "electric": Get(r, Key(23020, id)) > 0})
	}
	maps := map[string]bool{}
	for _, row := range e.Config.Tables["MapType"] {
		if Get(r, Key(14020, row.N("tid"))) != 0 {
			maps[strconv.FormatInt(row.N("tid"), 10)] = true
		}
	}
	return map[string]any{"mirrors": map[string]any{"buildings": buildings, "mapUnlock": maps}}, nil
}
