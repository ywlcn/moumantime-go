package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Rebuild the exact child/step/star and teacher sources from original
// schoolUtil.applyChildSkill/applyStepSkill/applyStarSkill/applyAppointEffects.
func (e *Engine) SchoolGrowthEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil
	}
	if err := e.SchoolMilestoneEffects(r, apply); err != nil {
		return err
	}
	for _, officer := range e.Config.Tables["SchoolOfficer"] {
		count := Get(r, Key(27112, officer.N("tid")))
		if count < 0 {
			return Deny("invalid school officer count")
		}
		for i, raw := range officer.A("build_list") {
			values := officer.A("per_value_list")
			if i >= len(values) {
				return Deny("school officer effect shape mismatch")
			}
			per := gameconfig.Number(values[i])
			if count == 0 {
				continue
			}
			if per < 0 || per > 9007199254740991/count {
				return Deny("school officer effect overflow")
			}
			n := per * count
			v := n / 1000
			if n%1000 != 0 {
				v++
			}
			if err := apply(e.Config.Constants.N("SCHOOL_OFFICER_EFFECT"), gameconfig.Number(raw), v); err != nil {
				return err
			}
		}
	}
	skills := func(ids []any, levels []int64, school int64) error {
		for i, raw := range ids {
			if i >= len(levels) {
				return Deny("school skill level shape mismatch")
			}
			lv := levels[i]
			if lv <= 0 {
				continue
			}
			id := gameconfig.Number(raw)
			row := e.Config.Get("Skill", id)
			if row == nil {
				return Deny("unknown school growth skill")
			}
			v, er := e.SkillValue(id, lv)
			if er != nil {
				return er
			}
			arg := row.N("effect_arg")
			if e.Config.Get("Effect", row.N("effect")).N("range") == 9999 {
				arg = school
			}
			if er = apply(row.N("effect"), arg, v); er != nil {
				return er
			}
		}
		return nil
	}
	repeated := func(ids []any, lv, school int64) error {
		levels := make([]int64, len(ids))
		for i := range levels {
			levels[i] = lv
		}
		return skills(ids, levels, school)
	}
	for _, child := range e.Config.Tables["SchoolChild"] {
		lv := Get(r, Key(3112, child.N("tid")))
		if lv > 0 {
			if err := repeated(child.A("skills"), lv, child.N("school")); err != nil {
				return err
			}
		}
	}
	for _, school := range e.Config.Tables["School"] {
		if lv := Get(r, Key(2112, school.N("tid"))); lv > 0 {
			if err := repeated(school.A("skills"), lv, school.N("tid")); err != nil {
				return err
			}
		}
	}
	star := e.Config.Get("SchoolStar", Get(r, 6112))
	if star == nil {
		return Deny("unknown school star")
	}
	levels := []int64{}
	for _, raw := range star.A("skill_lv") {
		levels = append(levels, gameconfig.Number(raw))
	}
	if err := skills(e.Config.Constants.A("SCHOOL_STAR_SKILL"), levels, 0); err != nil {
		return err
	}
	for _, giant := range e.Config.Tables["Giant"] {
		id := giant.N("tid")
		school := Get(r, Key(5112, id))
		if school == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 || Get(r, Key(1112, school)) == 0 {
			return Deny("invalid persisted school teacher")
		}
		cfg := e.Config.Get("School", school)
		step := e.Config.Get("SchoolTrendStep", Get(r, Key(9112, id)))
		if cfg == nil || step == nil {
			return Deny("school teacher definition missing")
		}
		var matches int64
		for _, raw := range giant.A("school_trends") {
			if inventContains(cfg.A("school_trends"), gameconfig.Number(raw)) {
				matches++
			}
		}
		value := max(int64(10), matches*step.N("appoint_value"))
		for _, raw := range e.Config.Constants.A("SCHOOL_APPOINT_EFFECTS") {
			if err := apply(gameconfig.Number(raw), school, value); err != nil {
				return err
			}
		}
	}
	return nil
}
