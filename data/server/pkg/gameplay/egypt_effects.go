package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) validateEgyptSkills(ids, levels []any) error {
	if len(levels) > 0 && len(ids) != len(levels) {
		return Deny("Egypt skill level mismatch")
	}
	for i, raw := range ids {
		skill := e.Config.Get("Skill", gameconfig.Number(raw))
		effect := e.Config.Get("Effect", skill.N("effect"))
		prop := e.Config.Get("Prop", effect.N("prop"))
		if skill == nil || effect == nil || prop == nil {
			return Deny("unknown Egypt skill")
		}
		owner := prop.N("owner")
		if owner != 11 && owner != 12 && effect.N("prop") != 1000 {
			return Deny("unsupported Egypt skill property")
		}
		switch effect.N("code_range") {
		case 0, 8, 11, 12, 153, 154, 155:
		default:
			return Deny("unsupported Egypt skill range")
		}
		lv := int64(1)
		if len(levels) > 0 {
			lv = gameconfig.Number(levels[i])
		}
		if _, err := e.SkillValue(skill.N("tid"), lv); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) EgyptEffects(r *storage.Role, apply func(effect, arg, value int64) error) error {
	if Get(r, Key(2004, 2040)) == 0 {
		return nil
	}
	skills := func(ids, levels []any, context int64) error {
		if err := e.validateEgyptSkills(ids, levels); err != nil {
			return err
		}
		for i, id := range ids {
			s := e.Config.Get("Skill", gameconfig.Number(id))
			lv := int64(1)
			if len(levels) > 0 {
				lv = gameconfig.Number(levels[i])
			}
			value, err := e.SkillValue(s.N("tid"), lv)
			if err != nil {
				return err
			}
			arg := s.N("effect_arg")
			if e.Config.Get("Effect", s.N("effect")).N("range") == 9999 {
				arg = context
			}
			if err = apply(s.N("effect"), arg, value); err != nil {
				return err
			}
		}
		return nil
	}
	for _, build := range e.Config.Tables["EgyptBuild"] {
		id := build.N("tid")
		lv := Get(r, Key(20113, id))
		if lv <= 0 {
			continue
		}
		if err := skills(build.A("unlock_skills"), nil, id); err != nil {
			return err
		}
		row := e.EgyptLevel(id, lv)
		for i, raw := range build.A("lv_effects") {
			if i >= len(row.A("lv_value")) {
				return Deny("Egypt level effects missing")
			}
			effect := gameconfig.Number(raw)
			arg := id
			if e.Config.Get("Prop", e.Config.Get("Effect", effect).N("prop")).N("owner") == 12 {
				for _, soldier := range e.Config.Tables["EgyptSoldierType"] {
					if soldier.N("build") == id {
						arg = soldier.N("tid")
					}
				}
			}
			if err := apply(effect, arg, gameconfig.Number(row.A("lv_value")[i])); err != nil {
				return err
			}
		}
	}
	for _, tech := range e.Config.Tables["EgyptTech"] {
		if Get(r, Key(9113, tech.N("tid"))) > 0 {
			if err := skills(tech.A("skills"), tech.A("skill_lvs"), 0); err != nil {
				return err
			}
		}
	}
	for _, god := range e.Config.Tables["EgyptGod"] {
		if lv := Get(r, Key(13113, god.N("tid"))); lv > 0 {
			levels := make([]any, len(god.A("skills")))
			for i := range levels {
				levels[i] = lv
			}
			if err := skills(god.A("skills"), levels, 0); err != nil {
				return err
			}
		}
	}
	if Get(r, Key(2004, 2048)) > 0 {
		for key := range r.Attributes {
			attribute, err := strconv.ParseInt(key, 10, 64)
			if err != nil || attribute < 100000 {
				continue
			}
			base := attribute % 100000
			table := ""
			if base == 2120 {
				table = "EgyptMissionTile"
			} else if base == 3120 {
				table = "EgyptMissionArea"
			}
			if table == "" || Get(r, attribute) == 0 {
				continue
			}
			row := e.Config.Get(table, attribute/100000)
			if row == nil {
				return Deny("unknown conquered Egypt location")
			}
			if err := skills(row.A("skill_list"), nil, 0); err != nil {
				return err
			}
		}
	}
	return e.egyptPyramidEffectsAt(Get(r, 43113), apply)
}

func (e *Engine) EgyptProps(r *storage.Role, build int64) (map[int64]float64, error) {
	return e.EgyptPropsAt(r, build, e.Sec())
}

func (e *Engine) EgyptPropsAt(r *storage.Role, build, at int64) (map[int64]float64, error) {
	b := e.Config.Get("EgyptBuild", build)
	if b == nil {
		return nil, Deny("unknown Egypt building")
	}
	values := map[int64]float64{}
	err := e.EgyptEffects(r, func(effect, arg, value int64) error {
		ef := e.Config.Get("Effect", effect)
		p := e.Config.Get("Prop", ef.N("prop"))
		if p.N("owner") != 11 {
			return nil
		}
		match := false
		switch ef.N("code_range") {
		case 11:
			match = arg == build
		case 154:
			match = true
		case 155:
			match = arg == b.N("type")
		default:
			return Deny("unsupported Egypt building effect range")
		}
		if match {
			values[p.N("tid")] += float64(value)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if b.N("type") == 102 && (Get(r, Key(2096, 4)) > 0 || Get(r, Key(1096, 4)) > at) {
		values[412] += float64(e.Config.Constants.N("EGYPT_CARD_ADD_PROD_RATE"))
	}
	values[411] += float64(Get(r, Key(38113, build))) * values[417]
	values[413] = (values[411]) * (1 + values[412]/1000)
	values[415] = values[413] * (1 + values[414]/1000)
	return values, nil
}

func (e *Engine) egyptFixedCost(r *storage.Role, kind, cost int64) (int64, error) {
	props, err := e.productionPropsAtWithFix(r, 101, e.Sec(), kind)
	if err != nil {
		return 0, err
	}
	value := props[-kind]
	fix := e.Config.Get("FixProp", kind)
	result := float64(cost)
	switch fix.N("type") {
	case 1:
		result *= 1 + value/1000
	case 2:
		result *= 1 - value/1000
	case 3:
		result += value
	case 4:
		result -= value
	}
	switch fix.N("trunc") {
	case 1:
		result = math.Ceil(result)
	case 2:
		result = math.Floor(result)
	}
	if result < 0 || result > 9e15 {
		return 0, Deny("Egypt fixed cost overflow")
	}
	return int64(result), nil
}
