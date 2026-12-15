package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) petPotential(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["PetPotential"] {
		if row.N("pet") == id && row.N("lv") == lv {
			return row
		}
	}
	return nil
}

func (e *Engine) UpgradePetPotential(r *storage.Role, id int64) error {
	return e.upgradePetPotential(r, id, true)
}

func (e *Engine) upgradePetPotential(r *storage.Role, id int64, settle bool) error {
	pet := e.Config.Get("Pet", id)
	lv := Get(r, Key(40071, id))
	row := e.petPotential(id, lv+1)
	if Get(r, Key(2004, 970)) == 0 || pet == nil || pet.B("holy") || !pet.B("unlock_potential") || Get(r, Key(1071, id)) == 0 || lv < 0 || row == nil {
		return Deny("pet potential unavailable or maximum")
	}
	cost := row.N("cost_count")
	exp := Get(r, Key(41071, id))
	if cost <= 0 || exp < cost {
		return Deny("pet travel experience insufficient")
	}
	if settle {
		if err := e.SettleProduction(r); err != nil {
			return err
		}
	}
	r.Set(Key(41071, id), exp-cost)
	r.Set(Key(40071, id), lv+1)
	return nil
}

func (e *Engine) AutoPetPotential(r *storage.Role) (any, error) {
	row := e.Config.Get("ButlerFun", 50)
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return nil, err
	}
	if Get(r, Key(2004, 970)) == 0 {
		return nil, Deny("pet module locked")
	}
	result := []any{}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	for _, pet := range e.Config.Tables["Pet"] {
		id := pet.N("tid")
		if pet.B("holy") || !pet.B("unlock_potential") || Get(r, Key(1071, id)) == 0 {
			continue
		}
		from := Get(r, Key(40071, id))
		for steps := 0; steps < len(e.Config.Tables["PetPotential"]); steps++ {
			next := e.petPotential(id, Get(r, Key(40071, id))+1)
			if next == nil || Get(r, Key(41071, id)) < next.N("cost_count") {
				break
			}
			if err := e.upgradePetPotential(r, id, false); err != nil {
				return nil, err
			}
		}
		if to := Get(r, Key(40071, id)); to > from {
			result = append(result, map[string]any{"tid": id, "fromLv": from, "toLv": to})
		}
	}
	return map[string]any{"petList": result}, nil
}

func (e *Engine) petPotentialEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	return e.cachedEffects(r, "fx:pet", e.collectPetPotentialEffects, apply)
}

func (e *Engine) collectPetPotentialEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, run := range e.Config.PetPotentialRuns() {
		id := run.Pet
		if Get(r, Key(1071, id)) == 0 {
			continue
		}
		for _, row := range run.Rows {
			if Get(r, Key(1071, id)) == 0 || Get(r, Key(40071, id)) < row.N("lv") {
				continue
			}
			if len(row.A("effects")) != len(row.A("effect_values")) {
				return Deny("invalid pet potential effects")
			}
			for _, giant := range row.A("giants") {
				for i, raw := range row.A("effects") {
					if err := apply(gameconfig.Number(raw), gameconfig.Number(giant), gameconfig.Number(row.A("effect_values")[i])); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
