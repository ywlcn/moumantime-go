package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Rebuild effects from durable state; login never adds another copy of a bonus.
func (e *Engine) companionEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	return e.cachedEffects(r, "fx:companion", e.collectCompanionEffects, apply)
}

func (e *Engine) collectCompanionEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if err := e.AstrologyEffects(r, apply); err != nil {
		return err
	}
	if err := e.WarOfficialEffects(r, apply); err != nil {
		return err
	}
	if err := e.SchoolGrowthEffects(r, apply); err != nil {
		return err
	}
	if err := e.EgyptEffects(r, apply); err != nil {
		return err
	}
	if err := e.InventEffects(r, apply); err != nil {
		return err
	}
	if err := e.TangMarketEffects(r, apply); err != nil {
		return err
	}
	if err := e.SongEffects(r, apply); err != nil {
		return err
	}
	if err := e.PloyEffects(r, apply); err != nil {
		return err
	}
	if err := e.RuneEffects(r, apply); err != nil {
		return err
	}
	if err := e.TreasureEffects(r, apply); err != nil {
		return err
	}
	if err := e.PetHolyEffects(r, apply); err != nil {
		return err
	}
	if err := e.schoolGiantEffects(r, apply); err != nil {
		return err
	}
	if err := e.petPotentialEffects(r, apply); err != nil {
		return err
	}
	if err := e.petLinkedEffects(r, apply); err != nil {
		return err
	}
	if err := e.assistantFigureEffects(r, apply); err != nil {
		return err
	}
	if err := e.bookEffects(r, apply); err != nil {
		return err
	}
	// River training bonuses are permanent, including after leaving a union.
	if lv := Get(r, 3165); lv != 0 {
		row := e.Config.Get("RiverAttr", lv)
		ids, values := e.Config.Constants.A("RIVER_ATTR"), row.A("build_attrs")
		if row == nil || len(ids) == 0 || len(ids) != len(values) {
			return Deny("invalid river training effects")
		}
		for i, raw := range ids {
			if err := apply(gameconfig.Number(raw), 0, gameconfig.Number(values[i])); err != nil {
				return err
			}
		}
	}
	skills := func(ids, levels []any, context int64) error {
		for i, raw := range ids {
			id := gameconfig.Number(raw)
			if id == 0 {
				continue
			}
			lv := int64(1)
			if len(levels) > 0 {
				if i >= len(levels) {
					return Deny("companion skill level mismatch")
				}
				lv = gameconfig.Number(levels[i])
			}
			if lv <= 0 {
				continue
			}
			s := e.Config.Get("Skill", id)
			if s == nil {
				return Deny("unknown companion skill")
			}
			v, err := e.SkillValue(id, lv)
			if err != nil {
				return err
			}
			arg := s.N("effect_arg")
			if e.Config.Get("Effect", s.N("effect")).N("range") == 9999 {
				arg = context
			}
			if err := apply(s.N("effect"), arg, v); err != nil {
				return err
			}
		}
		return nil
	}
	repeated := func(ids []any, lv, context int64) error {
		levels := make([]any, len(ids))
		for i := range levels {
			levels[i] = lv
		}
		return skills(ids, levels, context)
	}
	if err := repeated(e.Config.Constants.A("GIANT_STAR_RESONANCE_EXP_SKILL"), e.resonanceExp(r), 0); err != nil {
		return err
	}
	for _, suit := range e.Config.Tables["BookSuit"] {
		if err := repeated([]any{suit.N("skill")}, Get(r, Key(7163, suit.N("tid"))), 0); err != nil {
			return err
		}
	}
	if row := e.Config.Get("GiantStarResonanceLevel", Get(r, 2094)); row != nil {
		if err := skills(e.Config.Constants.A("GIANT_STAR_RESONANCE_LV_SKILL"), row.A("add_skill_level"), 0); err != nil {
			return err
		}
	}
	// Client carUtil applies level skills at fight_skill_lv, and every owned
	// car's improvement skills regardless of which appearance is equipped.
	for _, pet := range e.Config.Tables["Pet"] {
		id := pet.N("tid")
		if Get(r, Key(1071, id)) == 0 || pet.B("holy") {
			continue
		}
		for _, raw := range pet.A("giants") {
			giant := gameconfig.Number(raw)
			if err := repeated(pet.A("level_skills"), Get(r, Key(2071, id)), giant); err != nil {
				return err
			}
			if err := repeated(pet.A("star_skills"), Get(r, Key(3071, id))+1, giant); err != nil {
				return err
			}
		}
	}
	for _, suit := range e.Config.Tables["PetSuit"] {
		if err := repeated([]any{suit.N("skill")}, Get(r, Key(4071, suit.N("tid"))), 0); err != nil {
			return err
		}
	}
	for _, border := range e.Config.Tables["LeaderBorder"] {
		lv := Get(r, Key(30003, border.N("tid")))
		if lv <= 0 {
			continue
		}
		for _, raw := range border.A("skills") {
			skill := e.Config.Get("Skill", gameconfig.Number(raw))
			xs := e.Config.Get("ComLv", skill.N("upgrade_type")).A("arg1s")
			if len(xs) == 0 {
				return Deny("missing border skill curve")
			}
			if err := repeated([]any{raw}, min(lv, gameconfig.Number(xs[len(xs)-1])), 0); err != nil {
				return err
			}
		}
	}
	for _, figure := range e.Config.Tables["LeaderFigure"] {
		var weighted int64
		for i, raw := range figure.A("item") {
			level := Get(r, Key(34003, gameconfig.Number(raw)))
			if level == 0 {
				continue
			}
			if i >= len(figure.A("rate")) {
				return Deny("figure skill multiplier missing")
			}
			weighted += level * gameconfig.Number(figure.A("rate")[i])
		}
		if err := repeated(figure.A("skills"), weighted, 0); err != nil {
			return err
		}
	}
	if row := e.carLevel(r); row != nil {
		if err := repeated(row.A("skills"), row.N("fight_skill_lv"), 0); err != nil {
			return err
		}
	}
	for _, car := range e.Config.Tables["Car"] {
		if Get(r, Key(1098, car.N("tid"))) > 0 && car.N("improvement_item") != 0 {
			if err := repeated(car.A("level_skills"), Get(r, Key(8098, car.N("tid"))), 0); err != nil {
				return err
			}
		}
	}
	for _, m := range e.Config.Tables["Mate"] {
		id := m.N("tid")
		if Get(r, Key(1023, id)) == 0 {
			continue
		}
		lv := Get(r, Key(12023, id))
		ids := m.A("level_skills")
		levels := make([]any, len(ids))
		for i := range levels {
			v := lv / int64(len(ids))
			if int64(i) < lv%int64(len(ids)) {
				v++
			}
			levels[i] = v
		}
		if err := skills(ids, levels, id); err != nil {
			return err
		}
		stage, err := e.CurveValue(e.Config.Constants.N("MATE_CHARM_SKILL_LV"), lv)
		if err != nil {
			return err
		}
		for _, group := range [][]any{m.A("stage_skills"), {m.N("talent_skill")}, m.A("ext_talent_skill")} {
			if err := repeated(group, stage, id); err != nil {
				return err
			}
		}
		if err := skills(e.mateQuality(r, id).A("skills"), nil, id); err != nil {
			return err
		}
		for i, raw := range m.A("art_skill") {
			art := e.Config.Get("MateArtSkill", gameconfig.Number(raw))
			alv, err := e.CurveValue(art.N("skill_lv_config"), Get(r, Key(15023, id*10+int64(i))))
			if err != nil {
				return err
			}
			if err := repeated(art.A("skills"), alv, id); err != nil {
				return err
			}
		}
		for _, love := range e.Config.Tables["MateLoveLv"] {
			if love.N("mate") != id || love.N("lv") != Get(r, Key(7023, id)) {
				continue
			}
			if err := skills(love.A("skills"), love.A("skills_lv"), id); err != nil {
				return err
			}
			if giant := Get(r, Key(8023, id)); giant > 0 {
				if err := repeated(e.Config.Get("MateLove", id).A("love_skills"), love.N("love_skill_lv"), giant); err != nil {
					return err
				}
			}
		}
	}
	for _, skin := range e.Config.Tables["MateSkin"] {
		lv := Get(r, Key(4023, skin.N("tid")))
		if lv <= 0 || Get(r, Key(1023, skin.N("mate"))) == 0 {
			continue
		}
		levels := make([]any, len(skin.A("skills")))
		for i := range levels {
			if i >= len(skin.A("skill_configs")) {
				return Deny("mate skin skill curve mismatch")
			}
			v, err := e.CurveValue(gameconfig.Number(skin.A("skill_configs")[i]), lv)
			if err != nil {
				return err
			}
			levels[i] = v
		}
		if err := skills(skin.A("skills"), levels, skin.N("mate")); err != nil {
			return err
		}
	}
	for _, slot := range e.Config.Tables["AssistSlot"] {
		id := slot.N("tid")
		if slot.N("type") != 0 || Get(r, Key(4093, id)) == 0 {
			continue
		}
		for _, p := range e.Config.Tables["AssistPropLib"] {
			if p.N("slot") != id || Get(r, Key(25093, p.N("tid"))) == 0 {
				continue
			}
			effect, target, value, err := e.assistProperty(r, p)
			if err != nil {
				return err
			}
			if err := apply(effect, target, value); err != nil {
				return err
			}
		}
	}
	for _, spec := range []struct {
		table string
		key   int64
	}{{"AssistName", 30093}, {"AssistSuit", 29093}} {
		for _, row := range e.Config.Tables[spec.table] {
			if Get(r, Key(spec.key, row.N("tid"))) > 0 {
				if err := skills(row.A("skills"), row.A("skill_lvs"), 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) assistGroup(p gameconfig.Row) (gameconfig.Row, string) {
	if e.Config.Get("AssistEffect", p.N("effect")).N("effect_type") == 1 {
		return e.Config.Get("AssistBuildGroup", p.N("effect_arg")), "builds"
	}
	return e.Config.Get("AssistGiantGroup", p.N("effect_arg")), "giants"
}

func (e *Engine) assistProperty(r *storage.Role, p gameconfig.Row) (effect, target, value int64, err error) {
	ef := e.Config.Get("AssistEffect", p.N("effect"))
	group, key := e.assistGroup(p)
	index := Get(r, Key(6093, p.N("tid")))
	if index < 0 || index >= int64(len(group.A(key))) {
		return 0, 0, 0, Deny("invalid advisor target index")
	}
	target = gameconfig.Number(group.A(key)[index])
	pos, size := int64(-1), int64(0)
	for _, v := range e.Config.Tables["AssistEffect"] {
		if v.N("type") == ef.N("type") {
			if v.N("tid") == ef.N("tid") {
				pos = size
			}
			size++
		}
	}
	row := e.Config.Get("AssistQuality", Get(r, Key(3093, p.N("slot"))))
	if ef.N("type") == 0 {
		row = e.Config.Get("AssistLevel", Get(r, Key(4093, p.N("slot"))))
		if ef.N("effect_type") == 1 {
			pos = -1
			for i, raw := range e.Config.Constants.A("ASSIST_PROP_BUILD_LIST") {
				if gameconfig.Number(raw) == target {
					pos = size - 1 + int64(i)
					break
				}
			}
		}
	}
	if pos < 0 || pos >= int64(len(row.A("prop_value_min"))) || pos >= int64(len(row.A("prop_value_max"))) {
		return 0, 0, 0, Deny("invalid advisor effect bounds")
	}
	lo, hi := gameconfig.Number(row.A("prop_value_min")[pos]), gameconfig.Number(row.A("prop_value_max")[pos])
	rate := Get(r, Key(7093, p.N("tid")))
	if rate < 0 || rate > 1000 || hi < lo {
		return 0, 0, 0, Deny("invalid advisor effect roll")
	}
	return ef.N("effect"), target, lo + (hi-lo)*rate/1000, nil
}
