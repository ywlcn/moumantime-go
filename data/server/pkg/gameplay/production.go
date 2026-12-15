package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Resolve the client's additive + per-mille property tree for a building.
// Sources are reconstructed from durable unlock/level state, never stacked on login.
func (e *Engine) applyProductionSkills(ids, levels []any, context int64, apply func(int64, int64, float64) error) error {
	for i, raw := range ids {
		skill := e.Config.Get("Skill", gameconfig.Number(raw))
		if skill == nil {
			return Deny("unknown skill")
		}
		ef := e.Config.Get("Effect", skill.N("effect"))
		arg := skill.N("effect_arg")
		if ef.N("range") == 9999 {
			arg = context
		}
		level := int64(1)
		if len(levels) > 0 {
			if i >= len(levels) {
				return Deny("skill level mismatch")
			}
			level = gameconfig.Number(levels[i])
		}
		if level <= 0 {
			continue
		}
		value, err := e.SkillValue(skill.N("tid"), level)
		if err != nil {
			return err
		}
		if err := apply(skill.N("effect"), arg, float64(value)); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) collectProductionGlobals(r *storage.Role, apply func(int64, int64, int64) error) error {
	effects := func(effect, arg, value int64) error { return apply(effect, arg, value) }
	skills := func(ids, levels []any) error {
		return e.applyProductionSkills(ids, levels, 0, func(effect, arg int64, value float64) error {
			return apply(effect, arg, int64(value))
		})
	}
	if err := e.wonderEffects(r, effects); err != nil {
		return err
	}
	if err := e.wallEffects(r, effects); err != nil {
		return err
	}
	if err := e.researchEffects(r, effects); err != nil {
		return err
	}
	for _, t := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, t.N("tid"))) > 0 {
			if err := skills(t.A("skills"), nil); err != nil {
				return err
			}
		}
	}
	for _, product := range e.Config.Tables["TradeProduct"] {
		if Get(r, Key(5126, product.N("tid"))) > 0 {
			levels := make([]any, len(product.A("skills")))
			for i := range levels {
				levels[i] = product.N("skill_lv")
			}
			if err := skills(product.A("skills"), levels); err != nil {
				return err
			}
		}
	}
	for _, tool := range e.Config.Tables["Tool"] {
		if Get(r, Key(30020, tool.N("tid"))) != 0 {
			if err := skills(tool.A("skills"), nil); err != nil {
				return err
			}
		}
	}
	for _, p := range e.Config.Tables["PeopleAge"] {
		if p.N("age") <= Get(r, Key(1019, p.N("people"))) {
			if err := skills(p.A("skills"), p.A("skill_lvs")); err != nil {
				return err
			}
		}
	}
	for _, giant := range e.Config.Tables["Giant"] {
		id := giant.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		effect := e.giantEffect(r, id)
		if effect == nil {
			continue
		}
		level := e.Config.Get("GiantStar", Get(r, Key(8022, id))).N("talent_skill_lv")
		levels := make([]any, len(effect.A("talent_skills")))
		for i := range levels {
			levels[i] = level
		}
		if err := skills(effect.A("talent_skills"), levels); err != nil {
			return err
		}
	}
	for _, item := range e.Config.Tables["HouseItem"] {
		lv := Get(r, Key(1300, item.N("tid")))
		if lv <= 0 {
			continue
		}
		levels := make([]any, len(item.A("skill")))
		for i := range levels {
			levels[i] = lv
		}
		if err := skills(item.A("skill"), levels); err != nil {
			return err
		}
	}
	for _, suit := range e.Config.Tables["HouseSuit"] {
		lv := Get(r, Key(3300, suit.N("tid")))
		if lv > 0 && suit.N("skill") > 0 {
			if err := skills([]any{suit.N("skill")}, []any{lv}); err != nil {
				return err
			}
		}
	}
	if row := e.Config.Get("HouseLv", Get(r, 4300)); row != nil {
		if err := skills(e.Config.Constants.A("HOUSE_LV_SKILL_LIST"), row.A("skill_lv")); err != nil {
			return err
		}
	}
	return e.companionEffects(r, effects)
}

// prodHit is one resolved production effect. Replaying it does not look up Effect or Prop.
type prodHit struct {
	prop, owner, code, arg int64
	value                  float64
}

type prodIndex struct {
	hits []prodHit
}

func (idx *prodIndex) apply(build, buildType, res, mapID, fix int64, values map[int64]float64) float64 {
	if idx == nil {
		return 0
	}
	var fixed float64
	for _, h := range idx.hits {
		if fix > 0 && (h.prop == 1000 || h.prop == 1001) && h.arg == fix {
			fixed += h.value
		}
		if h.owner == 0 {
			values[h.prop] += h.value
			continue
		}
		if h.owner != 1 {
			continue
		}
		match := false
		switch h.code {
		case 1:
			match = h.arg == build
		case 102:
			match = h.arg == buildType
		case 103:
			match = h.arg == res
		case 104:
			match = h.arg == mapID
		}
		if match {
			values[h.prop] += h.value
		}
	}
	return fixed
}

func (e *Engine) productionEffectMeta(effect int64) (prop, code, owner int64, err error) {
	var ok bool
	if e.Config != nil {
		prop, code, ok = e.Config.EffectStat(effect)
	}
	if !ok {
		row := e.Config.Get("Effect", effect)
		if row == nil {
			return 0, 0, 0, Deny("unknown skill effect")
		}
		prop, code = row.N("prop"), row.N("code_range")
	}
	if e.Config != nil {
		var known bool
		owner, _, _, known = e.Config.PropStat(prop)
		if known {
			return prop, code, owner, nil
		}
	}
	p := e.Config.Get("Prop", prop)
	if p == nil {
		return 0, 0, 0, Deny("unknown skill property")
	}
	return prop, code, p.N("owner"), nil
}

func (e *Engine) productionEffectIndex(r *storage.Role) (*prodIndex, error) {
	if r != nil && r.EffectMemo != nil {
		if idx, ok := r.EffectMemo["fx:prod:idx"].(*prodIndex); ok {
			return idx, nil
		}
	}
	idx := &prodIndex{}
	err := e.cachedEffects(r, "fx:prod", e.collectProductionGlobals, func(effect, arg, value int64) error {
		prop, code, owner, err := e.productionEffectMeta(effect)
		if err != nil {
			return err
		}
		if owner == 1 {
			switch code {
			case 1, 102, 103, 104:
			default:
				return Deny("unsupported production effect range")
			}
		}
		idx.hits = append(idx.hits, prodHit{prop: prop, owner: owner, code: code, arg: arg, value: float64(value)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if r.EffectMemo == nil {
		r.EffectMemo = map[string]any{}
	}
	r.EffectMemo["fx:prod:idx"] = idx
	return idx, nil
}

func (e *Engine) productionProps(r *storage.Role, build int64) (map[int64]float64, error) {
	return e.productionPropsAt(r, build, e.Sec())
}

func (e *Engine) productionPropsAt(r *storage.Role, build, at int64) (map[int64]float64, error) {
	return e.productionPropsAtWithFix(r, build, at, 0)
}

func (e *Engine) productionPropsAtWithFix(r *storage.Role, build, at, fix int64) (map[int64]float64, error) {
	values := map[int64]float64{}
	if e.ResRushDiscount(r, build) {
		values[215] += float64(e.Config.Get("ResRushType", Get(r, 8129)).N("upgrade_dec"))
	}
	var fixedValue float64
	b := e.Config.Get("Build", build)
	if b.N("type") == 2 {
		var blessBonus int64
		if err := e.wallEffects(r, func(effect, arg, value int64) error {
			if e.Config.Get("Effect", effect).N("prop") == 9921 {
				blessBonus += value
			}
			return nil
		}); err != nil {
			return nil, err
		}
		values[202] += float64(e.blessCountAt(r, at)*e.Config.Constants.N("BLESS_PER_ADD")) * (1 + float64(blessBonus)/1000)
	}
	apply := func(effect, arg int64, v float64) error {
		prop, code, owner, err := e.productionEffectMeta(effect)
		if err != nil {
			return err
		}
		if fix > 0 && (prop == 1000 || prop == 1001) && arg == fix {
			fixedValue += v
		}
		if owner == 0 {
			values[prop] += v
			return nil
		}
		if owner != 1 {
			return nil
		} // Other owners are not production properties.
		match := false
		switch code {
		case 1:
			match = arg == build
		case 102:
			match = arg == b.N("type")
		case 103:
			match = arg == b.N("res_tid")
		case 104:
			match = arg == b.N("map")
		default:
			return Deny("unsupported production effect range")
		}
		if match {
			values[prop] += v
		}
		return nil
	}
	// Globals do not depend on the building. Resolve them once per effect-memo
	// generation and reuse that list for every workplace in the settle.
	idx, err := e.productionEffectIndex(r)
	if err != nil {
		return nil, err
	}
	fixedValue += idx.apply(build, b.N("type"), b.N("res_tid"), b.N("map"), fix, values)
	for _, giant := range e.Config.Tables["Giant"] {
		id := giant.N("tid")
		if Get(r, Key(1022, id)) == 0 || Get(r, Key(14022, id)) != build {
			continue
		}
		effect := e.giantEffect(r, id)
		if effect == nil {
			continue
		}
		workers, err := e.CurveValue(effect.N("worker_add"), Get(r, Key(2022, id)))
		if err != nil {
			return nil, err
		}
		bonus, err := e.schoolCapacity(r, id, 2)
		if err != nil {
			return nil, err
		}
		workers += bonus
		if err := apply(3028, build, float64(workers)); err != nil {
			return nil, err
		}
		fit := giant.N("build") == build
		for _, m := range effect.A("appoint_map") {
			fit = fit || gameconfig.Number(m) == b.N("map")
		}
		if fit && effect.N("appoint_skill") > 0 {
			value, err := e.SkillValue(effect.N("appoint_skill"), e.Config.Get("GiantStar", Get(r, Key(8022, id))).N("appoint_skill_lv"))
			if err != nil {
				return nil, err
			}
			if err := apply(3004, build, float64(value)); err != nil {
				return nil, err
			}
		}
	}
	if b.N("type") == 2 {
		if err := e.relativeProduction(r, build, apply); err != nil {
			return nil, err
		}
		embassy, err := ReadEmbassy(r)
		if err != nil {
			return nil, err
		}
		for _, rel := range embassy.Relations {
			g := rel.Giant
			id := rel.Seat*1000000 + g.ID
			if Get(r, Key(14022, id)) != build {
				continue
			}
			if err = apply(3028, build, float64(g.Work)); err != nil {
				return nil, err
			}
			fit := e.Config.Get("Giant", g.ID).N("build") == build
			for _, m := range e.Config.Get("GiantEffect", g.Effect).A("appoint_map") {
				if gameconfig.Number(m) == b.N("map") {
					fit = true
				}
			}
			if fit {
				value, er := e.fixedValue(r, 126, g.Appoint)
				if er != nil {
					return nil, er
				}
				if err = apply(3004, build, float64(value)); err != nil {
					return nil, err
				}
			}
		}
	}
	if Get(r, Key(3020, build)) > 0 {
		if err := e.applyProductionSkills(b.A("unlock_skills"), nil, build, apply); err != nil {
			return nil, err
		}
		row := e.BuildLevel(build, Get(r, Key(2020, build)))
		for i, ef := range b.A("lv_effects") {
			if i >= len(row.A("lv_value")) {
				return nil, Deny("building effect mismatch")
			}
			if err := apply(gameconfig.Number(ef), build, float64(gameconfig.Number(row.A("lv_value")[i]))); err != nil {
				return nil, err
			}
		}
	}
	e.BuildRemainingProductionEffects(r, build, at, values)
	memo := map[int64]float64{}
	var total func(int64, int) float64
	total = func(id int64, depth int) float64 {
		if depth > 16 {
			return 0
		}
		if v, ok := memo[id]; ok {
			return v
		}
		own := values[id]
		sum, rate := float64(0), float64(0)
		if children, ok := e.Config.PropChildren(id); ok {
			for _, child := range children {
				_, _, percent, _ := e.Config.PropStat(child)
				if percent {
					rate += values[child]
				} else {
					sum += total(child, depth+1)
				}
			}
		} else {
			for _, p := range e.Config.Tables["Prop"] {
				if p.N("belong") == id {
					if p.B("percent") {
						rate += values[p.N("tid")]
					} else {
						sum += total(p.N("tid"), depth+1)
					}
				}
			}
		}
		result := own + sum*(1+rate/1000)
		_, trunc, _, known := e.Config.PropStat(id)
		if !known {
			if row := e.Config.Get("Prop", id); row != nil {
				trunc = row.N("trunc")
			}
		}
		switch trunc {
		case 1:
			result = math.Ceil(result)
		case 2:
			result = math.Floor(result)
		}
		memo[id] = result
		return result
	}
	// Client build.getPropAByTid: workers * worker production supplies base production.
	perWorker := total(205, 0)
	values[201] += float64(Get(r, Key(4020, build))) * perWorker
	out := map[int64]float64{}
	if fix > 0 {
		out[-fix] = fixedValue
	}
	for _, id := range []int64{202, 205, 210, 212, 213, 215, 218, 9905, 9910, 9928, 9931} {
		out[id] = total(id, 0)
	}
	return out, nil
}

func (e *Engine) Factory(build int64) gameconfig.Row {
	for _, f := range e.Config.Tables["Factory"] {
		if f.N("build") == build {
			return f
		}
	}
	return nil
}

func (e *Engine) ProductionDerived(r *storage.Role) error {
	if derivedFresh(r) && r.DerivedSec == e.Sec() {
		r.Set(24002, max(0, min(Get(r, Key(13005, 100000)), Get(r, 5002))-Get(r, 8002)-Get(r, 23002)))
		return nil
	}
	r.DerivedStamp = 0
	if err := e.SyncBuildRemaining(r); err != nil {
		return err
	}
	workers, total, worth := int64(0), float64(0), float64(0)
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if b.N("type") != 2 || Get(r, Key(3020, id)) == 0 {
			continue
		}
		p, err := e.productionProps(r, id)
		if err != nil {
			return err
		}
		f := e.Factory(id)
		capacity := Get(r, Key(27020, f.N("tid")))*f.N("work_count") + int64(p[212])
		r.Set(Key(12020, id), capacity)
		r.Set(Key(31020, id), p[205])
		r.Set(Key(15099, id), p[205])
		r.Set(Key(7020, id), p[213])
		if Get(r, Key(2004, 5007)) > 0 {
			r.Set(Key(9005, b.N("res_tid")), max(Get(r, Key(9005, b.N("res_tid"))), int64(p[213])))
		}
		r.Set(Key(11099, id), p[213])
		workers += Get(r, Key(4020, id))
		total += p[213]
		worth += math.Floor(p[213] * float64(e.Config.Get("ProdShow", b.N("res_tid")).N("prod_worth")) / 1000)
	}
	r.Set(8002, workers)
	r.Set(24002, max(0, min(Get(r, Key(13005, 100000)), Get(r, 5002))-workers-Get(r, 23002)))
	r.Set(12001, max(Get(r, 12001), int64(total)))
	r.Set(14001, max(Get(r, 14001), int64(worth)))
	return nil
}

// Integrate production over blessing expirations; both login and online settlement
// use this path so reconnecting cannot erase a bonus earned before logout.
func (e *Engine) productionAmount(r *storage.Role, id, from, until, remainder int64) (int64, error) {
	amount := remainder
	for from < until {
		to := until
		period, end := e.Config.Constants.N("BLESS_DISAPPEAR_TIME"), Get(r, 5067)
		if homelessEnd := Get(r, Key(1096, 7)); homelessEnd > from {
			to = min(to, homelessEnd)
		}
		if period > 0 && from < end {
			count := (end - from + period - 1) / period
			to = min(to, end-(count-1)*period)
		}
		p, err := e.productionPropsAt(r, id, from)
		if err != nil {
			return 0, err
		}
		rate := math.Floor(p[213] * 1000)
		if rate < 0 || rate > 9e12 || float64(to-from)*rate > float64(9000000000000000-amount) {
			return 0, Deny("production amount exceeds safe limit")
		}
		amount += int64(rate) * (to - from)
		from = to
	}
	return amount, nil
}

func (e *Engine) SettleProduction(r *storage.Role) error {
	now := e.Sec()
	last := Get(r, 5020)
	if last == 0 {
		r.Set(5020, now)
		return e.SettlePeople(r)
	}
	if now <= last {
		return e.SettlePeople(r)
	}
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if b.N("type") != 2 || Get(r, Key(3020, id)) == 0 {
			continue
		}
		// Keep fractional output in durable metadata; repeated settlement cannot mint it twice.
		k := fmt.Sprintf("production:remainder:%d", id)
		amount, err := e.productionAmount(r, id, last, now, state(r)[k])
		if err != nil {
			return err
		}
		if err := e.Grant(r, NewAward(), b.N("res_tid"), amount/1000); err != nil {
			return err
		}
		state(r)[k] = amount % 1000
	}
	r.Set(5020, now)
	return e.SettlePeople(r)
}

func (e *Engine) AddWorker(r *storage.Role, id, count int64) error {
	b := e.Config.Get("Build", id)
	if b == nil || b.N("type") != 2 || Get(r, Key(3020, id)) == 0 || count < 1 || count > 100000 {
		return Deny("invalid worker assignment")
	}
	if err := e.ProductionDerived(r); err != nil {
		return err
	}
	if Get(r, Key(4020, id))+count > Get(r, Key(12020, id)) || count > Get(r, 24002) {
		return Deny("worker capacity or population insufficient")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(4020, id), Get(r, Key(4020, id))+count)
	return nil
}

func (e *Engine) FactoryLevel(r *storage.Role, id, count int64) error {
	f := e.Config.Get("Factory", id)
	b := f.N("build")
	if f == nil || count < 1 || count > maxConsumableCount || Get(r, Key(3020, b)) == 0 {
		return Deny("invalid factory upgrade")
	}
	row := e.BuildLevel(b, Get(r, Key(2020, b)))
	if Get(r, Key(27020, id))+count > row.N("factory_lv_limit") {
		return Deny("factory level limit")
	}
	items, costs := row.A("factory_cost_item"), row.A("factory_cost_count")
	if len(items) != len(costs) {
		return Deny("invalid factory costs")
	}
	for i, item := range items {
		cost := gameconfig.Number(costs[i])
		if cost < 0 || cost > math.MaxInt64/count {
			return Deny("invalid factory cost")
		}
		if err := Spend(r, gameconfig.Number(item), cost*count); err != nil {
			return err
		}
	}
	r.Set(Key(27020, id), Get(r, Key(27020, id))+count)
	return nil
}
