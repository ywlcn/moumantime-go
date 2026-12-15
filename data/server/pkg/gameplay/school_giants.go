package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SchoolGiantUpgrade struct {
	GiantTid int64 `json:"giantTid" msgpack:"giantTid"`
	FromStep int64 `json:"fromStep" msgpack:"fromStep"`
	EndStep  int64 `json:"endStep" msgpack:"endStep"`
}

func (e *Engine) schoolGiantState(r *storage.Role, id int64) (gameconfig.Row, []int64, error) {
	g := e.Config.Get("Giant", id)
	if Get(r, Key(2004, 3101)) == 0 || Get(r, Key(2004, 3105)) == 0 || g == nil || Get(r, Key(1022, id)) == 0 || len(g.A("school_trends")) == 0 || len(g.A("school_trends")) > len(e.Config.Constants.A("SCHOOL_TREND_LV_EFFECT")) {
		return nil, nil, Deny("school giant unavailable")
	}
	step := Get(r, Key(9112, id))
	row := e.Config.Get("SchoolTrendStep", step)
	if row == nil || row.N("lv_limit") <= 0 {
		return nil, nil, Deny("invalid school giant step")
	}
	levels := make([]int64, len(g.A("school_trends")))
	for i := range levels {
		levels[i] = Get(r, Key(8112, id*10+int64(i)+1))
		if levels[i] < 0 || levels[i] > row.N("lv_limit") {
			return nil, nil, Deny("invalid school giant level")
		}
	}
	return row, levels, nil
}

func (e *Engine) schoolGiantStepCost(r *storage.Role, id int64) (int64, error) {
	row, levels, err := e.schoolGiantState(r, id)
	if err != nil {
		return 0, err
	}
	if e.Config.Get("SchoolTrendStep", row.N("tid")+1) == nil {
		return 0, Deny("school giant at maximum step")
	}
	cost := row.N("step_cost")
	for _, lv := range levels {
		cost += (row.N("lv_limit") - lv) * row.N("lv_cost")
	}
	if cost < 0 || cost > 9007199254740991 {
		return 0, Deny("school giant cost overflow")
	}
	return cost, nil
}

// Uniform choice among unfinished trends is a documented local compatibility
// rule. Costs, levels, cumulative effects and request/response fields are original.
func (e *Engine) DevelopSchoolGiant(r *storage.Role, op string, id int64) (any, error) {
	if op == "giantLvUpAll" {
		if Get(r, Key(2004, 3113)) == 0 {
			return nil, Deny("school all-giant upgrade locked")
		}
		if err := e.SettleProduction(r); err != nil {
			return nil, err
		}
		ids := []int64{}
		for id := range e.Config.Index["Giant"] {
			if Get(r, Key(1022, id)) > 0 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		result := []SchoolGiantUpgrade{}
		for _, id := range ids {
			from := Get(r, Key(9112, id))
			for steps := 0; steps < len(e.Config.Tables["SchoolTrendStep"]); steps++ {
				if e.Config.Get("SchoolTrendStep", Get(r, Key(9112, id))+1) == nil {
					break
				}
				cost, err := e.schoolGiantStepCost(r, id)
				if err != nil {
					return nil, err
				}
				if Get(r, Key(13112, id)) < cost {
					break
				}
				if _, err = e.developSchoolGiant(r, "giantLvUpOneKey", id); err != nil {
					return nil, err
				}
			}
			if to := Get(r, Key(9112, id)); to > from {
				result = append(result, SchoolGiantUpgrade{id, from, to})
			}
		}
		return result, nil
	}
	if op == "giantLvUpOneKey" && Get(r, Key(2004, 3110)) == 0 {
		return nil, Deny("school one-key upgrade locked")
	}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	return e.developSchoolGiant(r, op, id)
}

func (e *Engine) developSchoolGiant(r *storage.Role, op string, id int64) (any, error) {
	row, levels, err := e.schoolGiantState(r, id)
	if err != nil {
		return nil, err
	}
	if e.Config.Get("SchoolTrendStep", row.N("tid")+1) == nil {
		return nil, Deny("school giant at maximum step")
	}
	prestige := Get(r, Key(13112, id))
	cost := row.N("lv_cost")
	eligible := []int{}
	for i, lv := range levels {
		if lv < row.N("lv_limit") {
			eligible = append(eligible, i)
		}
	}
	index := -1
	switch op {
	case "giantLvUp":
		if len(eligible) == 0 {
			return nil, Deny("school giant needs step upgrade")
		}
		x, err := randomBelow(int64(len(eligible)))
		if err != nil {
			return nil, err
		}
		index = eligible[x]
	case "giantStepUp":
		if len(eligible) > 0 {
			return nil, Deny("school giant trends incomplete")
		}
		cost = row.N("step_cost")
	case "giantLvUpOneKey":
		cost, err = e.schoolGiantStepCost(r, id)
		if err != nil {
			return nil, err
		}
	default:
		return nil, Deny("unknown school giant operation")
	}
	if cost < 0 || prestige < cost {
		return nil, Deny("insufficient school prestige")
	}
	r.Set(Key(13112, id), prestige-cost)
	if index >= 0 {
		key := id*10 + int64(index) + 1
		r.Set(Key(8112, key), levels[index]+1)
		return key, nil
	}
	for i := range levels {
		r.Set(Key(8112, id*10+int64(i)+1), 0)
	}
	r.Set(Key(9112, id), row.N("tid")+1)
	return map[string]any{}, nil
}

func (e *Engine) schoolTrendValue(r *storage.Role, id int64, index int) (int64, error) {
	step := Get(r, Key(9112, id))
	if step < 0 || step >= int64(len(e.Config.Tables["SchoolTrendStep"])) {
		return 0, Deny("invalid school trend step")
	}
	var v int64
	for s := int64(0); s <= step; s++ {
		row := e.Config.Get("SchoolTrendStep", s)
		if row == nil || index >= len(row.A("effect_values")) {
			return 0, Deny("missing school trend effect")
		}
		level := row.N("lv_limit")
		if s == step {
			level = Get(r, Key(8112, id*10+int64(index)+1))
		}
		if level < 0 || level > row.N("lv_limit") {
			return 0, Deny("invalid school trend level")
		}
		v += gameconfig.Number(row.A("effect_values")[index]) * level
	}
	return v, nil
}

func (e *Engine) schoolGiantEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil
	}
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		for i := range g.A("school_trends") {
			v, err := e.schoolTrendValue(r, id, i)
			if err != nil {
				return err
			}
			if v > 0 {
				if err = apply(gameconfig.Number(e.Config.Constants.A("SCHOOL_TREND_LV_EFFECT")[i]), id, v); err != nil {
					return err
				}
			}
		}
		step := Get(r, Key(9112, id))
		if step <= 0 {
			continue
		}
		for _, raw := range e.giantEffect(r, id).A("school_star_skills") {
			skill := e.Config.Get("Skill", gameconfig.Number(raw))
			if skill == nil {
				return Deny("unknown school giant skill")
			}
			v, err := e.SkillValue(skill.N("tid"), step)
			if err != nil {
				return err
			}
			arg := skill.N("effect_arg")
			if e.Config.Get("Effect", skill.N("effect")).N("range") == 9999 {
				arg = id
			}
			if err = apply(skill.N("effect"), arg, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) schoolGiantPower(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return 0, nil
	}
	var total int64
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if Get(r, Key(1022, id)) == 0 || len(g.A("school_trends")) == 0 {
			continue
		}
		step := Get(r, Key(9112, id))
		row := e.Config.Get("SchoolTrendStep", step)
		if row == nil || row.N("lv_limit") <= 0 {
			return 0, Deny("invalid school giant power")
		}
		previous := e.Config.Get("SchoolTrendStep", step-1).N("lv_power")
		value := float64(previous)
		for i := range g.A("school_trends") {
			value += float64(Get(r, Key(8112, id*10+int64(i)+1))) * float64(row.N("lv_power")-previous) / float64(int64(len(g.A("school_trends")))*row.N("lv_limit"))
		}
		total += int64(math.Ceil(value + float64(row.N("step_power"))))
	}
	return total, nil
}

func (e *Engine) schoolCapacity(r *storage.Role, id int64, index int) (int64, error) {
	if Get(r, Key(2004, 3101)) == 0 || len(e.Config.Get("Giant", id).A("school_trends")) <= index {
		return 0, nil
	}
	return e.schoolTrendValue(r, id, index)
}
