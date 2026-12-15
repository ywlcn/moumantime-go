package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) PloyEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if err := e.ployMythFrontEffects(r, apply); err != nil {
		return err
	}
	skills := func(ids []any, level int64) error {
		if level <= 0 {
			return nil
		}
		for _, raw := range ids {
			id := gameconfig.Number(raw)
			row := e.Config.Get("Skill", id)
			if row == nil {
				return Deny("unknown strategy skill")
			}
			v, err := e.SkillValue(id, level)
			if err != nil {
				return err
			}
			if err := apply(row.N("effect"), row.N("effect_arg"), v); err != nil {
				return err
			}
		}
		return nil
	}
	for _, row := range e.Config.Tables["Ploy"] {
		id := row.N("tid")
		if !e.ployNormal(id) {
			continue
		}
		lv := Get(r, Key(16122, id))
		if err := skills(row.A("effect"), lv); err != nil {
			return err
		}
		if err := skills(row.A("deduce_effect"), Get(r, Key(23122, id))); err != nil {
			return err
		}
	}
	for _, row := range e.Config.Tables["PloySmallType"] {
		slot := row.N("tid")
		id := Get(r, Key(3122, slot))
		if id == 0 {
			continue
		}
		if !e.ployNormal(id) {
			if e.ployMythType(id) == 0 {
				return Deny("mythic strategy effects unavailable")
			}
			// Myth combat auras come from MythPloySkill / fight_skill; the slot
			// only contributes shared study (研悟) skills after equip.
			if err := skills(row.A("skill"), Get(r, Key(14122, slot))); err != nil {
				return err
			}
			continue
		}
		if err := skills(e.Config.Get("Ploy", id).A("skill"), Get(r, Key(2122, slot))); err != nil {
			return err
		}
		if err := skills(row.A("skill"), Get(r, Key(14122, slot))); err != nil {
			return err
		}
	}
	for _, row := range e.Config.Tables["PloyIllustrate"] {
		if err := skills(row.A("skill"), Get(r, Key(1122, row.N("tid")))); err != nil {
			return err
		}
	}
	if row := e.Config.Get("PloyResonance", Get(r, 15122)); row != nil {
		if err := skills(row.A("skill"), Get(r, 15122)); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) PloyPower(r *storage.Role) (int64, error) {
	power := int64(0)
	add := func(v int64) error {
		if v < 0 || power > 9007199254740991-v {
			return Deny("strategy power overflow")
		}
		power += v
		return nil
	}
	for _, row := range e.Config.Tables["MythPloyFront"] {
		if Get(r, Key(21122, row.N("tid"))) > 0 && Get(r, Key(16122, row.N("myth_ploy"))) == 0 {
			if err := e.ployMythSkillCheck(row.A("skills")); err != nil {
				return 0, err
			}
			if err := add(row.N("power")); err != nil {
				return 0, err
			}
		}
	}
	for _, row := range e.Config.Tables["Ploy"] {
		id := row.N("tid")
		if !e.ployNormal(id) {
			continue
		}
		if Get(r, Key(9122, id)) > 0 {
			if err := add(row.N("add_power")); err != nil {
				return 0, err
			}
		}
		if lv := Get(r, Key(16122, id)); lv > 0 {
			v, err := e.CurveValue(row.N("level_power"), lv)
			if err != nil {
				return 0, err
			}
			if err := add(v); err != nil {
				return 0, err
			}
		}
		if lv := Get(r, Key(23122, id)); lv > 0 {
			v, err := e.CurveValue(row.N("deduce_power"), lv)
			if err != nil {
				return 0, err
			}
			if err := add(v); err != nil {
				return 0, err
			}
		}
	}
	for _, slot := range e.Config.Tables["PloySmallType"] {
		id := Get(r, Key(3122, slot.N("tid")))
		if id == 0 {
			continue
		}
		row := e.Config.Get("Ploy", id)
		lv := Get(r, Key(2122, slot.N("tid")))
		v := row.N("formation_power") * lv * row.N("formation_power_rate") / 1000
		if err := add(v); err != nil {
			return 0, err
		}
		v, err := e.CurveValue(slot.N("level_power"), Get(r, Key(14122, slot.N("tid"))))
		if err != nil {
			return 0, err
		}
		if err := add(v); err != nil {
			return 0, err
		}
	}
	for _, row := range e.Config.Tables["PloyIllustrate"] {
		if lv := Get(r, Key(1122, row.N("tid"))); lv > 0 {
			v, err := e.CurveValue(row.N("level_power"), lv)
			if err != nil {
				return 0, err
			}
			if err := add(v); err != nil {
				return 0, err
			}
		}
	}
	return power, nil
}
