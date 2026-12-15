package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) petEvolve(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["PetEvolve"] {
		if row.N("pet") == id && row.N("lv") == lv {
			return row
		}
	}
	return nil
}

func (e *Engine) petSkill(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["PetSkill"] {
		if row.N("quality") == e.Config.Get("Pet", id).N("quality") && row.N("lv") == lv {
			return row
		}
	}
	return nil
}

func (e *Engine) LinkPet(r *storage.Role, id, slot int64) error {
	row := e.Config.Get("PetSlot", slot)
	if row == nil {
		return Deny("invalid pet slot")
	}
	if id != 0 {
		pet := e.Config.Get("Pet", id)
		if Get(r, Key(2004, 970)) == 0 || row.N("mod") != 0 && Get(r, Key(2004, row.N("mod"))) == 0 {
			return Deny("pet slot locked")
		}
		if pet == nil || Get(r, Key(1071, id)) == 0 {
			return Deny("normal pet unavailable")
		}
		if err := e.ValidatePetHolyFormation(r, id, slot); err != nil {
			return err
		}
		if e.petEvolve(id, Get(r, Key(33071, id))) == nil {
			return Deny("invalid pet evolution")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	// Move, replacing the destination occupant. Rebuild the reverse map.
	for _, p := range e.Config.Tables["Pet"] {
		r.Set(Key(7071, p.N("tid")), 0)
	}
	for _, s := range e.Config.Tables["PetSlot"] {
		sid := s.N("tid")
		current := Get(r, Key(13071, sid))
		if current == id && id != 0 {
			current = 0
		}
		if sid == slot {
			current = id
		}
		r.Set(Key(13071, sid), current)
		if current != 0 {
			r.Set(Key(7071, current), sid)
		}
	}
	return nil
}

func (e *Engine) petLinkedEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, slot := range e.Config.Tables["PetSlot"] {
		id := Get(r, Key(13071, slot.N("tid")))
		if id == 0 {
			continue
		}
		pet := e.Config.Get("Pet", id)
		if pet.B("holy") {
			continue
		}
		if pet == nil || pet.B("holy") || Get(r, Key(1071, id)) == 0 {
			return Deny("invalid linked pet")
		}
		skill := func(id, lv int64) error {
			if lv <= 0 {
				return nil
			}
			s := e.Config.Get("Skill", id)
			v, err := e.SkillValue(id, lv)
			if err != nil {
				return err
			}
			return apply(s.N("effect"), s.N("effect_arg"), v)
		}
		for i, raw := range pet.A("rise_skills") {
			if err := skill(gameconfig.Number(raw), Get(r, Key(32071, id*10+int64(i)+1))); err != nil {
				return err
			}
		}
		if lv := Get(r, Key(36071, id)); lv > 0 {
			row := e.petSkill(id, lv)
			if row == nil || len(row.A("skills")) != len(row.A("skill_lvs")) {
				return Deny("invalid pet skill")
			}
			for i, raw := range row.A("skills") {
				if err := skill(gameconfig.Number(raw), gameconfig.Number(row.A("skill_lvs")[i])); err != nil {
					return err
				}
			}
		}
		row := e.petEvolve(id, Get(r, Key(33071, id)))
		if row == nil || len(row.A("effects")) != len(row.A("effect_params")) || len(row.A("effects")) != len(row.A("effect_values")) {
			return Deny("invalid pet effects")
		}
		for i, raw := range row.A("effects") {
			if err := apply(gameconfig.Number(raw), gameconfig.Number(row.A("effect_params")[i]), gameconfig.Number(row.A("effect_values")[i])); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) petTeam(r *storage.Role, team *battle.Team) error {
	team.Pets = []int64{}
	seen := map[int64]bool{}
	for _, slot := range e.Config.Tables["PetSlot"] {
		id := Get(r, Key(13071, slot.N("tid")))
		if id == 0 {
			continue
		}
		if e.Config.Get("Pet", id).B("holy") {
			continue
		}
		if seen[id] || Get(r, Key(1071, id)) == 0 {
			return Deny("invalid pet formation")
		}
		seen[id] = true
		row := e.petEvolve(id, Get(r, Key(33071, id)))
		if row == nil {
			return Deny("missing pet evolution")
		}
		lv := int64(0)
		star := Get(r, Key(3071, id))
		threshold := int64(-1)
		for _, v := range e.Config.Tables["PetFightSkillLv"] {
			if v.N("tid") <= star && v.N("tid") > threshold {
				threshold = v.N("tid")
				lv = v.N("fight_lv")
			}
		}
		if lv < 1 {
			return Deny("missing pet fight level")
		}
		team.Pets = append(team.Pets, row.N("tid"))
		team.Skills = append(team.Skills, battle.ExtraSkill{Tid: row.N("fight_skill"), Level: lv})
		if row.N("evolve_skill") != 0 {
			team.Skills = append(team.Skills, battle.ExtraSkill{Tid: row.N("evolve_skill"), Level: row.N("evolve_skill_lv")})
		}
	}
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	if err := e.petLinkedEffects(r, func(effect, arg, value int64) error {
		if effect == 6008 {
			team.Bonuses[arg] += value
		}
		return nil
	}); err != nil {
		return err
	}
	if err := e.PetHolyTeam(r, team); err != nil {
		return err
	}
	if err := e.RuneTeam(r, team); err != nil {
		return err
	}
	if err := e.InventTeam(r, team); err != nil {
		return err
	}
	if err := e.FireArmourGiantTeam(r, team); err != nil {
		return err
	}
	if err := e.TreasureCombatExtras(r, team); err != nil {
		return err
	}
	if err := e.FireArmourEffectTeam(r, team); err != nil {
		return err
	}
	if err := e.FireArmourLevelTeam(r, team); err != nil {
		return err
	}
	return e.PloyMythFrontTeam(r, team)
}

func (e *Engine) petExtraPower(r *storage.Role) (int64, error) {
	var power int64
	for _, pet := range e.Config.Tables["Pet"] {
		id := pet.N("tid")
		if pet.B("holy") || Get(r, Key(1071, id)) == 0 {
			continue
		}
		power += e.petEvolve(id, Get(r, Key(33071, id))).N("add_power") + e.petSkill(id, Get(r, Key(36071, id))).N("add_power")
		power += e.petPotential(id, Get(r, Key(40071, id))).N("add_power")
		for i := range pet.A("rise_skills") {
			v, err := e.CurveValue(pet.N("rise_power"), Get(r, Key(32071, id*10+int64(i)+1)))
			if err != nil {
				return 0, err
			}
			power += v
		}
	}
	for _, slot := range e.Config.Tables["PetSlot"] {
		id := Get(r, Key(13071, slot.N("tid")))
		if id == 0 {
			continue
		}
		pet := e.Config.Get("Pet", id)
		if pet.B("holy") {
			continue
		}
		if pet == nil || pet.B("holy") || Get(r, Key(1071, id)) == 0 {
			return 0, Deny("invalid linked pet")
		}
		power += pet.N("formation_power") * (Get(r, Key(3071, id)) + 1) * pet.N("formation_power_rate") / 1000
	}
	return power, nil
}
