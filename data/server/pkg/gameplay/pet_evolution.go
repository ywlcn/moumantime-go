package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) EvolvePet(r *storage.Role, op string, id int64) error {
	petID := id
	if op == "rise" {
		petID = id / 10
	}
	pet := e.Config.Get("Pet", petID)
	if pet.B("holy") {
		return e.EvolveHolyPet(r, op, id)
	}
	if pet == nil || pet.B("holy") || Get(r, Key(1071, petID)) == 0 || Get(r, Key(2004, 970)) == 0 || Get(r, Key(2004, 977)) == 0 {
		return Deny("pet evolution locked")
	}
	lv := Get(r, Key(33071, petID))
	row := e.petEvolve(petID, lv)
	if row == nil || len(pet.A("rise_skills")) == 0 {
		return Deny("pet cannot evolve")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	switch op {
	case "rise":
		part := id % 10
		if part < 1 || part > int64(len(pet.A("rise_skills"))) {
			return Deny("invalid pet part")
		}
		current := Get(r, Key(32071, id))
		minimum := int64(1000000)
		first := int64(0)
		for i := range pet.A("rise_skills") {
			p := int64(i) + 1
			v := Get(r, Key(32071, petID*10+p))
			if v < minimum {
				minimum = v
				first = p
			}
		}
		limit := e.Config.Constants.N("PET_RISE_LIMIT_RED")
		if pet.N("quality") == 5 {
			limit = e.Config.Constants.N("PET_RISE_LIMIT_ORANGE")
		}
		if current < 0 || current >= limit || row.N("limit_rise") > 0 && current >= row.N("limit_rise") || first != part {
			return Deny("pet part order or limit")
		}
		if _, err := e.SkillValue(gameconfig.Number(pet.A("rise_skills")[part-1]), current+1); err != nil {
			return err
		}
		cost, err := e.CurveValue(pet.N("rise_cost"), current+1)
		if err != nil {
			return err
		}
		if cost <= 0 {
			return Deny("invalid pet rise cost")
		}
		if err = Spend(r, e.Config.Constants.N("PET_RISE_COST"), cost); err != nil {
			return err
		}
		r.Set(Key(32071, id), current+1)
		minimum = 1000000
		for i := range pet.A("rise_skills") {
			minimum = min(minimum, Get(r, Key(32071, petID*10+int64(i)+1)))
		}
		// Local rule: a complete round of parts unlocks the matching rise_lv skill.
		skillLV := int64(0)
		for _, s := range e.Config.Tables["PetSkill"] {
			if s.N("quality") == pet.N("quality") && s.N("rise_lv") <= minimum {
				skillLV = max(skillLV, s.N("lv"))
			}
		}
		r.Set(Key(36071, petID), skillLV)
	case "evolve":
		next := e.petEvolve(petID, lv+1)
		if lv < 0 || lv >= e.Config.Constants.N("PET_EVOLVE_LIMIT") || next == nil || Get(r, Key(3071, petID)) < next.N("need_star") {
			return Deny("pet evolution requirement")
		}
		for i := range pet.A("rise_skills") {
			if Get(r, Key(32071, petID*10+int64(i)+1)) < next.N("need_rise") {
				return Deny("pet parts incomplete")
			}
		}
		// Client treats cost_items as alternatives. Pick the first affordable row.
		if len(next.A("cost_items")) > 0 {
			paid := false
			for _, raw := range next.A("cost_items") {
				pair, ok := raw.([]any)
				if !ok || len(pair) != 2 {
					return Deny("invalid pet evolution cost")
				}
				item, count := gameconfig.Number(pair[0]), gameconfig.Number(pair[1])
				if count <= 0 {
					return Deny("invalid pet evolution amount")
				}
				if Get(r, Key(13005, item)) >= count {
					if err := Spend(r, item, count); err != nil {
						return err
					}
					paid = true
					break
				}
			}
			if !paid {
				return Deny("pet evolution material insufficient")
			}
		}
		if next.B("up_star") {
			star := Get(r, Key(3071, petID))
			cost, err := e.CurveValue(pet.N("star_com"), star+1)
			if err != nil {
				return err
			}
			if cost <= 0 {
				return Deny("invalid evolution star cost")
			}
			if err = Spend(r, petID, cost); err != nil {
				return err
			}
			r.Set(Key(3071, petID), star+1)
		}
		r.Set(Key(33071, petID), lv+1)
	default:
		return Deny("invalid pet evolution operation")
	}
	return nil
}
