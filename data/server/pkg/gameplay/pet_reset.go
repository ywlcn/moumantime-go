package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Reset only the verified base progression. Evolved/risen/holy pets need
// their additional reset rules and must not lose state through this path.
func (e *Engine) ResetPet(r *storage.Role, id int64) (*Award, error) {
	pet := e.Config.Get("Pet", id)
	if pet == nil || pet.B("holy") || Get(r, Key(2004, 970)) == 0 || Get(r, Key(1071, id)) == 0 {
		return nil, Deny("normal pet unavailable")
	}
	if Get(r, Key(33071, id)) != 0 {
		return nil, Deny("evolved pet reset not implemented")
	}
	for part := range pet.A("rise_skills") {
		if Get(r, Key(32071, id*10+int64(part)+1)) != 0 {
			return nil, Deny("risen pet reset not implemented")
		}
	}
	initial := e.Config.Constants.N("PET_INIT_LV")
	lv, star := Get(r, Key(2071, id)), Get(r, Key(3071, id))
	stage := e.Config.Get("PetEvolveStage", 0)
	maxStar := stage.N("max_star")
	if lv < initial || lv > e.Config.Constants.N("PET_LV_MAX") || star < 0 || star > maxStar {
		return nil, Deny("invalid pet progression")
	}
	// Client getResetInfo refunds only stars above the stage reset floor.
	// Never raise a pet below that floor; cfg556 base stage retains all 0..26.
	if stage == nil || stage.N("reset_star") < 0 || stage.N("reset_star") > maxStar {
		return nil, Deny("invalid pet reset floor")
	}
	resetStar := min(star, stage.N("reset_star"))
	a := NewAward()
	if lv == initial && star == resetStar {
		return a, nil
	}
	sum := func(curve, first, end int64) (int64, error) {
		var total int64
		for level := first; level <= end; level++ {
			value, err := e.CurveValue(curve, level)
			if err != nil {
				return 0, err
			}
			if value < 0 || value > 9007199254740991-total {
				return 0, Deny("pet refund overflow")
			}
			total += value
		}
		return total, nil
	}
	food, err := sum(pet.N("lv_cost"), initial, lv-1)
	if err != nil {
		return nil, err
	}
	cards, err := sum(pet.N("star_com"), resetStar+1, star)
	if err != nil {
		return nil, err
	}
	fees := e.Config.Constants.A("PET_RESET_COST_COUNT")
	if len(fees) == 0 || e.Config.Constants.N("PET_RESET_COST") <= 0 {
		return nil, Deny("missing pet reset cost")
	}
	// Index zero is the current (unevolved) stage, not the level or star.
	if err = Spend(r, e.Config.Constants.N("PET_RESET_COST"), gameconfig.Number(fees[0])); err != nil {
		return nil, err
	}
	r.Set(Key(2071, id), initial)
	r.Set(Key(3071, id), resetStar)
	if err = e.Grant(r, a, e.Config.Constants.N("PET_LV_COST_ITEM"), food); err != nil {
		return nil, err
	}
	if err = e.Grant(r, a, id, cards); err != nil {
		return nil, err
	}
	return a, nil
}
