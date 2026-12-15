package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) godhoodBattleBonuses(r *storage.Role) map[int64]int64 {
	values := map[int64]int64{}
	// Pet suits 11/12 apply the same global battle-property effect as godhood.
	for _, suit := range e.Config.Tables["PetSuit"] {
		skill := e.Config.Get("Skill", suit.N("skill"))
		if skill.N("effect") == 6008 {
			if v, err := e.SkillValue(suit.N("skill"), Get(r, Key(4071, suit.N("tid")))); err == nil {
				values[skill.N("effect_arg")] += v
			}
		}
	}
	for _, god := range e.Config.Tables["GiantGodhood"] {
		id := god.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		for i, raw := range god.A("stage_effect") {
			if gameconfig.Number(raw) != 6008 || i >= len(god.A("stage_effect_param")) || i >= len(god.A("stage_effect_value")) {
				continue
			}
			v, err := e.CurveValue(gameconfig.Number(god.A("stage_effect_value")[i]), Get(r, Key(47022, id)))
			if err == nil {
				values[gameconfig.Number(god.A("stage_effect_param")[i])] += v
			}
		}
	}
	return values
}

func (e *Engine) effectStat(id int64) (prop, code int64) {
	if e != nil && e.Config != nil {
		if prop, code, ok := e.Config.EffectStat(id); ok {
			return prop, code
		}
		row := e.Config.Get("Effect", id)
		return row.N("prop"), row.N("code_range")
	}
	return 0, 0
}

func (e *Engine) giantDevelopmentBonus(r *storage.Role, id int64, index int) (flat, rate int64, err error) {
	soldier, age := int64(0), int64(0)
	if giant := e.Config.Get("Giant", id); giant != nil {
		soldier = giant.N("soldier_type")
		age = giant.N("age")
	}
	rateProp, flatProp := int64(104+index), int64(112+index)
	err = e.facilityEffects(r, func(effect, arg, value int64) error {
		prop, code := e.effectStat(effect)
		if code == 114 && arg == soldier {
			if prop == rateProp {
				rate += value
			}
			if prop == flatProp {
				flat += value
			}
		}
		return nil
	})
	if err != nil {
		return
	}
	err = e.wonderEffects(r, func(effect, arg, value int64) error {
		prop, _ := e.effectStat(effect)
		if prop == rateProp {
			rate += value
		}
		return nil
	})
	if err != nil {
		return
	}
	err = e.wallEffects(r, func(effect, arg, value int64) error {
		prop, _ := e.effectStat(effect)
		if prop == rateProp {
			rate += value
		}
		return nil
	})
	if err != nil {
		return
	}
	err = e.researchEffects(r, func(effect, arg, value int64) error {
		prop, code := e.effectStat(effect)
		if code == 111 || code == 2 && arg == id || code == 114 && arg == soldier {
			if prop == rateProp {
				rate += value
			}
			if prop == flatProp {
				flat += value
			}
		}
		return nil
	})
	if err != nil {
		return
	}
	err = e.companionEffects(r, func(effect, arg, value int64) error {
		prop, code := e.effectStat(effect)
		match := false
		switch code {
		case 2:
			match = arg == id
		case 111:
			match = true
		case 114:
			match = arg == soldier
		case 112:
			match = arg == age
		}
		if match {
			if prop == rateProp {
				rate += value
			}
			if prop == flatProp {
				flat += value
			}
		}
		return nil
	})
	if err != nil {
		return
	}
	if row := e.carLevel(r); row != nil {
		// Existing car bonuses are independent of book development.
		rate += row.N("dmg_hp_rate")
	}
	// Preserve the existing local leadership conversion only. Firepower and
	// armour now feed their own derived properties and level battle path.
	if err = e.petPotentialEffects(r, func(effect, arg, value int64) error {
		prop, _ := e.effectStat(effect)
		if arg == id && prop == 111 {
			flat += value
		}
		return nil
	}); err != nil {
		return
	}
	for _, car := range e.Config.Tables["Car"] {
		if Get(r, Key(1098, car.N("tid"))) > 0 && len(car.A("effect_value")) > index {
			rate += gameconfig.Number(car.A("effect_value")[index])
		}
	}
	rateCode, flatCode := int64(1012+index*100), int64(1021+index*100)
	applyEffect := func(effect, value int64) {
		if effect == rateCode {
			rate += value
		}
		if effect == flatCode {
			flat += value
		}
	}
	for _, node := range e.Config.GiantNodes(id) {
		if Get(r, Key(29022, node.N("tid"))) == 0 {
			continue
		}
		effects, values := node.A("effect"), node.A("effect_value")
		for i, raw := range effects {
			if i < len(values) {
				applyEffect(gameconfig.Number(raw), gameconfig.Number(values[i]))
			}
		}
	}
	for _, member := range e.Config.GiantComboMembers(id) {
		for _, row := range e.Config.ComboSkillLevels(member.N("group")) {
			if row.N("skill_lv") != Get(r, Key(1167, row.N("skill_id"))) {
				continue
			}
			effects, values := row.A("effects"), row.A("effect_values")
			for i, raw := range effects {
				if i < len(values) {
					applyEffect(gameconfig.Number(raw), gameconfig.Number(values[i]))
				}
			}
		}
	}
	apply := func(skills []any, lv int64) error {
		for _, raw := range skills {
			s := e.Config.Get("Skill", gameconfig.Number(raw))
			prop, _ := e.effectStat(s.N("effect"))
			if prop != rateProp {
				continue
			}
			v, er := e.SkillValue(s.N("tid"), lv)
			if er != nil {
				return er
			}
			rate += v
		}
		return nil
	}
	for _, skin := range e.Config.GiantSkins(id) {
		if err = apply(skin.A("skills"), Get(r, Key(18022, skin.N("tid")))); err != nil {
			return
		}
	}
	wine := e.Config.Get("GiveWineLevel", Get(r, Key(26022, id)))
	for i, raw := range e.Config.Constants.A("GIANT_GIVE_WINE_SKILL") {
		if i < len(wine.A("skill_lv")) {
			if err = apply([]any{raw}, gameconfig.Number(wine.A("skill_lv")[i])); err != nil {
				return
			}
		}
	}
	for _, eq := range e.Config.Tables["GiantEquip"] {
		if eq.N("tid") == id || Get(r, Key(22022, eq.N("tid"))) == id {
			if err = apply(eq.A("base_skills"), Get(r, Key(21022, eq.N("tid")))); err != nil {
				return
			}
		}
	}
	god := e.Config.Get("GiantGodhood", id)
	if god != nil {
		for _, pair := range []struct {
			key   string
			level int64
		}{{"effect", Get(r, Key(46022, id))}, {"stage_effect", Get(r, Key(47022, id))}, {"engrav_effect", Get(r, Key(50022, id))}} {
			if pair.level <= 0 {
				continue
			}
			values := god.A(pair.key + "_value")
			for i, raw := range god.A(pair.key) {
				if i >= len(values) {
					return 0, 0, Deny("invalid godhood effects")
				}
				effect := gameconfig.Number(raw)
				v, er := e.CurveValue(gameconfig.Number(values[i]), pair.level)
				if er != nil {
					return 0, 0, er
				}
				applyEffect(effect, v)
			}
		}
	}
	return
}
