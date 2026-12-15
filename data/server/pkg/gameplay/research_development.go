package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) craftLevel(id, level int64) gameconfig.Row {
	for _, row := range e.Config.Tables["CraftEffect"] {
		if row.N("node") == id && row.N("lv") == level {
			return row
		}
	}
	return nil
}

func (e *Engine) researchPower(r *storage.Role) (int64, error) {
	var value int64
	for _, node := range e.Config.Tables["Mastery"] {
		id := node.N("tid")
		lv := Get(r, Key(3107, id))
		if lv > 0 {
			value += e.Config.Get("MasteryLv", id*100+lv).N("add_power")
		}
	}
	for _, row := range e.Config.Tables["MasteryAgeSkill"] {
		lv := Get(r, Key(14107, row.N("age")))
		if lv > 0 {
			n, err := e.CurveValue(row.N("level_power"), lv)
			if err != nil {
				return 0, err
			}
			value += n
		}
	}
	for _, node := range e.Config.Tables["Craft"] {
		value += e.craftLevel(node.N("tid"), Get(r, Key(2311, node.N("tid")))).N("power")
	}
	return value, nil
}

func (e *Engine) ResearchDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if state(r)["mastery:cost-day"] != day {
		state(r)["mastery:cost-day"] = day
		r.Set(8107, 0)
	}
}

func (e *Engine) researchEffects(r *storage.Role, apply func(effect, arg, value int64) error) error {
	return e.cachedEffects(r, "fx:research", e.collectResearchEffects, apply)
}

func (e *Engine) collectResearchEffects(r *storage.Role, apply func(effect, arg, value int64) error) error {
	skills := func(ids []any, levels []any, level int64) error {
		for i, raw := range ids {
			lv := level
			if len(levels) > 0 {
				if i >= len(levels) {
					return Deny("research skill levels missing")
				}
				lv = gameconfig.Number(levels[i])
			}
			if lv <= 0 {
				continue
			}
			id := gameconfig.Number(raw)
			s := e.Config.Get("Skill", id)
			v, err := e.SkillValue(id, lv)
			if err != nil {
				return err
			}
			if err = apply(s.N("effect"), s.N("effect_arg"), v); err != nil {
				return err
			}
		}
		return nil
	}
	for _, row := range e.Config.Tables["Mastery"] {
		if err := skills(row.A("skill"), nil, Get(r, Key(3107, row.N("tid")))); err != nil {
			return err
		}
	}
	for _, row := range e.Config.Tables["MasteryAgeSkill"] {
		if err := skills(row.A("skill"), nil, Get(r, Key(14107, row.N("age")))); err != nil {
			return err
		}
	}
	for _, node := range e.Config.Tables["Craft"] {
		row := e.craftLevel(node.N("tid"), Get(r, Key(2311, node.N("tid"))))
		if row == nil {
			continue
		}
		for _, pair := range [][2]string{{"normal_skills", "normal_skills_lv"}, {"score_skills", "score_skills_lv"}} {
			if err := skills(row.A(pair[0]), row.A(pair[1]), 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) fixedPropertyBonus(r *storage.Role, id int64) (float64, error) {
	v, err := e.productionPropsAtWithFix(r, -1, e.Sec(), id)
	return v[-id], err
}

func (e *Engine) fixedValue(r *storage.Role, id, base int64) (int64, error) {
	v, err := e.fixedPropertyBonus(r, id)
	if err != nil {
		return 0, err
	}
	row := e.Config.Get("FixProp", id)
	value := float64(base)
	switch row.N("type") {
	case 1:
		value *= 1 + v/1000
	case 2:
		value *= 1 - v/1000
	case 3:
		value += v
	case 4:
		value -= v
	}
	if row.N("trunc") == 1 {
		value = math.Ceil(value)
	} else if row.N("trunc") == 2 {
		value = math.Floor(value)
	}
	if value < 0 || value > 9007199254740991 {
		return 0, Deny("research modifier out of range")
	}
	return int64(value), nil
}

func (e *Engine) researchSeconds(r *storage.Role, base, fix int64) (int64, error) {
	cut, err := e.fixedPropertyBonus(r, fix)
	if err != nil {
		return 0, err
	}
	rate, err := e.fixedPropertyBonus(r, 120)
	if err != nil {
		return 0, err
	}
	if rate <= -1000 {
		return 0, Deny("invalid research efficiency")
	}
	v := math.Max(1, math.Floor(float64(base)*(1-cut/1000)/(1+rate/1000)))
	if v > 9007199254740991 {
		return 0, Deny("research time exceeds limit")
	}
	return int64(v), nil
}

func (e *Engine) AdvancedResearch(r *storage.Role, module, op string, id int64, diamond bool) error {
	mastery := module == "mastery"
	mod, active, start, end, lvBase, lastAd, flag, aidList, aidTime := int64(8010), int64(1311), int64(3311), int64(4311), int64(2311), int64(5311), int64(49051), int64(18012), int64(19012)
	prefix, costFix, timeFix := "CRAFT", int64(80), int64(81)
	if mastery {
		mod, active, start, end, lvBase, lastAd, flag, aidList, aidTime = 5001, 2107, 4107, 5107, 3107, 13107, 25051, 11012, 13012
		prefix, costFix, timeFix = "MASTERY", 46, 47
	}
	if Get(r, Key(2004, mod)) == 0 {
		return Deny("research module locked")
	}
	if op == "ageUpgrade" {
		level := Get(r, Key(14107, id))
		found := false
		for _, row := range e.Config.Tables["Mastery"] {
			if row.N("age") == id {
				found = true
				if Get(r, Key(3107, row.N("tid"))) <= level {
					return Deny("mastery age requirements not met")
				}
			}
		}
		if !found || id > Get(r, 1007) {
			return Deny("invalid mastery age")
		}
		if err := e.SettleProduction(r); err != nil {
			return err
		}
		r.Set(Key(14107, id), level+1)
		return nil
	}
	if op == "speedUpAd" {
		if Get(r, active) == 0 || Get(r, end) <= e.Sec() {
			return Deny("no active research")
		}
		if diamond {
			if err := Spend(r, 101000, e.Config.Constants.N(prefix+"_DIAMOND_ACCELERATE_COST")); err != nil {
				return err
			}
		} else {
			if Get(r, lastAd) > 0 && e.Sec() < Get(r, lastAd)+e.Config.Constants.N(prefix+"_ACCELERATE_CD") {
				return Deny("free research acceleration cooling down")
			}
			r.Set(lastAd, e.Sec())
		}
		r.Set(end, max(e.Sec(), Get(r, end)-e.Config.Constants.N("AD_"+prefix+"_SPEED_UP_TIME")))
		return nil
	}
	if op == "nodeUpgradeFinish" {
		id = Get(r, active)
		if id == 0 {
			return nil
		}
		if Get(r, end) > e.Sec() {
			return Deny("research not finished")
		}
		if err := e.SettleProduction(r); err != nil {
			return err
		}
		if mastery {
			seconds := e.Config.Get("MasteryLv", id*100+Get(r, Key(lvBase, id))).N("time")
			total := max(state(r)["mastery:study-seconds"], Get(r, 9107)*60) + seconds
			state(r)["mastery:study-seconds"] = total
			r.Set(9107, total/60)
		}
		r.Set(Key(lvBase, id), Get(r, Key(lvBase, id))+1)
		r.Set(active, 0)
		r.Set(start, 0)
		r.Set(end, 0)
		r.Set(flag, false)
		clearResearchAid(r, aidList, aidTime)
		return nil
	}
	if op != "nodeUpgradeStart" {
		return Deny("unknown research operation")
	}
	if Get(r, active) != 0 {
		return Deny("research already active")
	}
	lv := Get(r, Key(lvBase, id))
	var row gameconfig.Row
	items, counts := "costs", "costs_count"
	if mastery {
		node := e.Config.Get("Mastery", id)
		if node == nil || node.N("age") > Get(r, 1007) {
			return Deny("mastery age locked")
		}
		if lv == 0 {
			previous := [][]int64{nil, nil, nil, {1, 2}, {2}, {3}, {5}, {4}, {6}, {6, 7}}
			n := id % 100
			if n < 0 || n >= int64(len(previous)) {
				return Deny("unknown mastery node")
			}
			for _, p := range previous[n] {
				if Get(r, Key(lvBase, id-n+p)) == 0 {
					return Deny("previous mastery required")
				}
			}
		}
		row = e.Config.Get("MasteryLv", id*100+lv)
		if e.Config.Get("MasteryLv", id*100+lv+1) == nil {
			return Deny("mastery maximum reached")
		}
		items, counts = "cost_item", "cost_count"
	} else {
		row = e.craftLevel(id, lv)
		next := e.craftLevel(id, lv+1)
		if row == nil || next == nil {
			return Deny("craft maximum reached")
		}
		for _, con := range row.A("unlock_con") {
			if err := e.Require(r, con, 0); err != nil {
				return err
			}
		}
	}
	if row == nil || len(row.A(items)) != len(row.A(counts)) {
		return Deny("invalid research configuration")
	}
	seconds, err := e.researchSeconds(r, row.N("time"), timeFix)
	if err != nil {
		return err
	}
	costs := make([]int64, len(row.A(items)))
	for i, raw := range row.A(counts) {
		costs[i], err = e.fixedValue(r, costFix, gameconfig.Number(raw))
		if err != nil {
			return err
		}
		costs[i] = max(1, costs[i])
		if Get(r, Key(13005, gameconfig.Number(row.A(items)[i]))) < costs[i] {
			return Deny("insufficient research materials")
		}
	}
	for i, raw := range row.A(items) {
		if err = Spend(r, gameconfig.Number(raw), costs[i]); err != nil {
			return err
		}
	}
	r.Set(active, id)
	r.Set(start, e.Sec())
	r.Set(end, e.Sec()+seconds)
	r.Set(flag, false)
	clearResearchAid(r, aidList, aidTime)
	if mastery {
		day := (e.Sec() + 28800) / 86400
		if state(r)["mastery:cost-day"] != day {
			state(r)["mastery:cost-day"] = day
			r.Set(8107, 0)
		}
		if len(costs) > 0 {
			r.Set(8107, Get(r, 8107)+costs[0])
		}
	}
	return nil
}
