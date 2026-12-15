package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) ActivatePetSuit(r *storage.Role, id int64) error {
	row := e.Config.Get("PetSuit", id)
	lv := Get(r, Key(4071, id))
	if row == nil || Get(r, Key(2004, 970)) == 0 || lv < 0 || lv >= int64(len(row.A("star"))) || len(row.A("pets")) == 0 {
		return Deny("pet suit unavailable or maximum")
	}
	star := gameconfig.Number(row.A("star")[lv])
	for _, raw := range row.A("pets") {
		pet := gameconfig.Number(raw)
		if Get(r, Key(1071, pet)) == 0 || Get(r, Key(3071, pet)) < star {
			return Deny("pet suit members incomplete")
		}
	}
	if _, err := e.SkillValue(row.N("skill"), lv+1); err != nil {
		return err
	}
	if _, err := e.CurveValue(row.N("level_power"), lv+1); err != nil {
		return err
	}
	r.Set(Key(4071, id), lv+1)
	return nil
}

// Wish selection is independent of pet ownership and preserves capture progress.
func (e *Engine) SetPetWish(r *storage.Role, id int64) error {
	pet := e.Config.Get("Pet", id)
	if Get(r, Key(2004, 970)) == 0 || pet == nil || pet.B("pool_ban") || pet.N("quality") != e.Config.Constants.N("PET_WISH_QUALITY") {
		return Deny("pet wish unavailable")
	}
	r.Set(5071, id)
	return nil
}

// Normal pet progression follows cfg556 petUtil and the per-level ComLv curves.
func (e *Engine) PetDevelop(r *storage.Role, op string, id, count int64) error {
	pet := e.Config.Get("Pet", id)
	if pet == nil || pet.B("holy") || Get(r, Key(2004, 970)) == 0 || Get(r, Key(1071, id)) == 0 {
		return Deny("normal pet unavailable")
	}
	switch op {
	case "levelUp":
		level := Get(r, Key(2071, id))
		maximum := e.Config.Constants.N("PET_LV_MAX")
		if count < 1 || count > maximum || level < 1 || level > maximum-count {
			return Deny("invalid pet level range")
		}
		var cost int64
		for next := level + 1; next <= level+count; next++ {
			star, err := e.CurveValue(pet.N("lv_need_star"), next)
			if err != nil {
				return err
			}
			if Get(r, Key(3071, id)) < star {
				return Deny("pet star requirement incomplete")
			}
			value, err := e.CurveValue(pet.N("lv_cost"), next-1)
			if err != nil {
				return err
			}
			if value < 0 || value > 9007199254740991-cost {
				return Deny("invalid pet level cost")
			}
			cost += value
		}
		if err := Spend(r, e.Config.Constants.N("PET_LV_COST_ITEM"), cost); err != nil {
			return err
		}
		r.Set(Key(2071, id), level+count)
	case "starUp":
		star := Get(r, Key(3071, id))
		maximum, err := e.petMaxStar(id)
		if err != nil {
			return err
		}
		stage := e.Config.Get("PetEvolveStage", Get(r, Key(33071, id)))
		if stage == nil || star >= min(maximum, stage.N("max_star")) {
			return Deny("pet evolution required or star maximum")
		}
		cost, err := e.CurveValue(pet.N("star_com"), star+1)
		if err != nil {
			return err
		}
		if cost <= 0 {
			return Deny("invalid pet star cost")
		}
		if err = Spend(r, id, cost); err != nil {
			return err
		}
		r.Set(Key(3071, id), star+1)
	default:
		return Deny("unknown pet progression")
	}
	return nil
}
