package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Holy constellation effects apply as stars are lit, including before awakening.
// Bind effects apply while the holy pet occupies a formation slot.
func (e *Engine) PetHolyEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	skill := func(id, lv int64) error {
		if id == 0 || lv <= 0 {
			return nil
		}
		row := e.Config.Get("Skill", id)
		if row == nil {
			return Deny("missing holy pet skill")
		}
		value, err := e.SkillValue(id, lv)
		if err != nil {
			return err
		}
		return apply(row.N("effect"), row.N("effect_arg"), value)
	}
	for _, p := range e.Config.Tables["Pet"] {
		if !p.B("holy") {
			continue
		}
		id := p.N("tid")
		for _, row := range e.holyStars(id) {
			for _, raw := range row.A("level_skills") {
				if err := skill(gameconfig.Number(raw), Get(r, Key(46071, row.N("tid")))); err != nil {
					return err
				}
			}
		}
		if Get(r, Key(1071, id)) == 0 {
			continue
		}
		for i, raw := range p.A("rise_skills") {
			if err := skill(gameconfig.Number(raw), Get(r, Key(32071, id*10+int64(i)+1))); err != nil {
				return err
			}
		}
		ev := e.petEvolve(id, Get(r, Key(33071, id)))
		if ev == nil {
			return Deny("missing holy evolution")
		}
		if len(ev.A("effects")) != len(ev.A("effect_params")) || len(ev.A("effects")) != len(ev.A("effect_values")) {
			return Deny("invalid holy evolution effects")
		}
		for i, raw := range ev.A("effects") {
			if err := apply(gameconfig.Number(raw), gameconfig.Number(ev.A("effect_params")[i]), gameconfig.Number(ev.A("effect_values")[i])); err != nil {
				return err
			}
		}
		linked := false
		for _, slot := range e.Config.Tables["PetSlot"] {
			if Get(r, Key(13071, slot.N("tid"))) == id {
				linked = true
			}
		}
		bound := Get(r, Key(47071, id))
		if !linked || bound == 0 {
			continue
		}
		if Get(r, Key(1071, bound)) == 0 {
			return Deny("missing holy follower")
		}
		follower := e.Config.Get("Pet", bound)
		for i, raw := range follower.A("rise_skills_fake") {
			if err := skill(gameconfig.Number(raw), Get(r, Key(32071, bound*10+int64(i)+1))); err != nil {
				return err
			}
		}
		boundEvolve := e.petEvolve(bound, Get(r, Key(33071, bound)))
		if boundEvolve == nil || len(boundEvolve.A("effects_fake")) != len(boundEvolve.A("effect_params_fake")) || len(boundEvolve.A("effects_fake")) != len(boundEvolve.A("effect_values_fake")) {
			return Deny("invalid holy follower evolution")
		}
		for i, raw := range boundEvolve.A("effects_fake") {
			if err := apply(gameconfig.Number(raw), gameconfig.Number(boundEvolve.A("effect_params_fake")[i]), gameconfig.Number(boundEvolve.A("effect_values_fake")[i])); err != nil {
				return err
			}
		}
		if lv := Get(r, Key(36071, bound)); lv > 0 {
			row := e.petSkill(bound, lv)
			if row == nil || len(row.A("skills_fake")) != len(row.A("skill_lvs")) {
				return Deny("invalid holy follower skill")
			}
			for i, raw := range row.A("skills_fake") {
				if err := skill(gameconfig.Number(raw), gameconfig.Number(row.A("skill_lvs")[i])); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) PetHolyPower(r *storage.Role) (int64, error) {
	power := int64(0)
	curve := func(id, lv int64) error {
		if id == 0 || lv <= 0 {
			return nil
		}
		v, err := e.CurveValue(id, lv)
		if err != nil {
			return err
		}
		power += v
		return nil
	}
	for _, p := range e.Config.Tables["Pet"] {
		if !p.B("holy") {
			continue
		}
		id := p.N("tid")
		rows, count, err := e.holyCount(r, id)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if err = curve(row.N("level_power"), Get(r, Key(46071, row.N("tid")))); err != nil {
				return 0, err
			}
		}
		if Get(r, Key(1071, id)) == 0 {
			continue
		}
		power += p.N("add_power")
		ev := e.petEvolve(id, Get(r, Key(33071, id)))
		if ev == nil {
			return 0, Deny("missing holy evolution")
		}
		power += ev.N("add_power")
		for i := range p.A("rise_skills") {
			if err = curve(p.N("rise_power"), Get(r, Key(32071, id*10+int64(i)+1))); err != nil {
				return 0, err
			}
		}
		for _, slot := range e.Config.Tables["PetSlot"] {
			if Get(r, Key(13071, slot.N("tid"))) != id {
				continue
			}
			power += p.N("formation_power") * count * p.N("formation_power_rate") / 1000
			if bound := Get(r, Key(47071, id)); bound != 0 {
				b := e.Config.Get("Pet", bound)
				power += b.N("formation_power") * (Get(r, Key(3071, bound)) + 1) * b.N("formation_power_rate") / 1000 * e.Config.Constants.N("BIND_FIX_BIND") / 1000
			}
		}
	}
	return power, nil
}

// Called by petTeam after the ordinary pet loop. Uses the exact evolved holy
// and follower-assist skill IDs from cfg556 rather than an arbitrary damage buff.
func (e *Engine) PetHolyTeam(r *storage.Role, team *battle.Team) error {
	for _, slot := range e.Config.Tables["PetSlot"] {
		id := Get(r, Key(13071, slot.N("tid")))
		p := e.Config.Get("Pet", id)
		if p == nil || !p.B("holy") {
			continue
		}
		if err := e.ValidatePetHolyFormation(r, id, slot.N("tid")); err != nil {
			return err
		}
		row := e.petEvolve(id, Get(r, Key(33071, id)))
		if row == nil {
			return Deny("missing holy evolution")
		}
		team.Pets = append(team.Pets, row.N("tid"))
		for _, star := range e.holyStars(id) {
			kind := star.N("fight_skill_type")
			lv := Get(r, Key(46071, star.N("tid")))
			if kind < 1 || kind > 3 || lv <= 0 {
				continue
			}
			fields := []string{"holy_skill_1", "holy_skill_2", "holy_skill_3"}
			team.Skills = append(team.Skills, battle.ExtraSkill{Tid: row.N(fields[kind-1]), Level: lv, Passive: kind != 1})
		}
		if bound := Get(r, Key(47071, id)); bound != 0 {
			b := e.petEvolve(bound, Get(r, Key(33071, bound)))
			if b == nil || Get(r, Key(1071, bound)) == 0 {
				return Deny("invalid holy follower")
			}
			lv := int64(0)
			for _, v := range e.Config.Tables["PetFightSkillLv"] {
				if v.N("tid") <= Get(r, Key(3071, bound)) {
					lv = max(lv, v.N("fight_lv"))
				}
			}
			if b.N("assist_fight_skill") != 0 && lv > 0 {
				team.Skills = append(team.Skills, battle.ExtraSkill{Tid: b.N("assist_fight_skill"), Level: lv})
			}
			if b.N("assist_evolve_skill") != 0 {
				team.Skills = append(team.Skills, battle.ExtraSkill{Tid: b.N("assist_evolve_skill"), Level: b.N("evolve_skill_lv")})
			}
		}
	}
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	return e.PetHolyEffects(r, func(effect, arg, value int64) error {
		if effect == 6008 {
			team.Bonuses[arg] += value
		}
		return nil
	})
}

// EvolveHolyPet is selected by the shared pet rise/evolve routes for holy pets.
func (e *Engine) EvolveHolyPet(r *storage.Role, op string, id int64) error {
	petID := id
	if op == "rise" {
		petID = id / 10
	}
	p, err := e.holyPet(r, petID, true)
	if err != nil {
		return err
	}
	lv := Get(r, Key(33071, petID))
	row := e.petEvolve(petID, lv)
	if row == nil || lv < 0 || lv >= e.Config.Constants.N("HOLY_PET_EVOLVE_LIMIT") {
		return Deny("holy evolution limit")
	}
	if Get(r, Key(2004, 977)) == 0 {
		return Deny("pet evolution locked")
	}
	minimum := int64(1 << 60)
	first := int64(0)
	for i := range p.A("rise_skills") {
		part := int64(i) + 1
		v := Get(r, Key(32071, petID*10+part))
		if v < minimum {
			minimum = v
			first = part
		}
	}
	var cost, item int64
	switch op {
	case "rise":
		part := id % 10
		current := Get(r, Key(32071, id))
		if part != first || current < 0 || current >= row.N("limit_rise") || current >= e.Config.Constants.N("HOLY_PET_RISE_LV_LIMIT") {
			return Deny("holy rise order or limit")
		}
		cost, err = e.CurveValue(p.N("rise_cost"), current+1)
		item = e.Config.Constants.N("PET_RISE_COST")
	case "evolve":
		next := e.petEvolve(petID, lv+1)
		if next == nil || minimum < next.N("need_rise") {
			return Deny("holy parts incomplete")
		}
		costs := next.A("cost_items")
		if len(costs) != 1 {
			return Deny("invalid holy evolution cost")
		}
		pair, ok := costs[0].([]any)
		if !ok || len(pair) != 2 {
			return Deny("invalid holy evolution cost")
		}
		item = gameconfig.Number(pair[0])
		cost = gameconfig.Number(pair[1])
	default:
		return Deny("invalid holy evolution request")
	}
	if err != nil {
		return err
	}
	if cost <= 0 || item <= 0 {
		return Deny("invalid holy development cost")
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	if err = Spend(r, item, cost); err != nil {
		return err
	}
	if op == "rise" {
		r.Set(Key(32071, id), Get(r, Key(32071, id))+1)
	} else {
		r.Set(Key(33071, petID), lv+1)
	}
	return nil
}
