package gameplay

import "shiguang/pkg/storage"

func (e *Engine) petMaxStar(id int64) (int64, error) {
	last := int64(-1)
	for _, row := range e.Config.Tables["PetEvolve"] {
		if row.N("pet") == id {
			last = max(last, row.N("lv"))
		}
	}
	last = min(last, e.Config.Constants.N("PET_EVOLVE_LIMIT"))
	row := e.Config.Get("PetEvolveStage", last)
	if last < 0 || row == nil {
		return 0, Deny("pet evolution configuration missing")
	}
	return row.N("max_star"), nil
}

func (e *Engine) grantPet(r *storage.Role, a *Award, id, n int64) error {
	pet := e.Config.Get("Pet", id)
	if pet == nil || n < 0 || n > 9007199254740991 {
		return Deny("invalid pet reward")
	}
	if n == 0 {
		return nil
	}
	if Get(r, Key(2005, id)) > 9007199254740991-n || Get(r, Key(13005, id)) > 9007199254740991-n {
		return Deny("pet inventory overflow")
	}
	// Holy pets have an explicit unlockHoly request. Their cards stay in the
	// inventory until that separate progression is performed.
	if pet.B("holy") {
		r.Set(Key(13005, id), Get(r, Key(13005, id))+n)
		r.Set(Key(2005, id), Get(r, Key(2005, id))+n)
		a.IDs = append(a.IDs, Key(13005, id))
		a.Counts = append(a.Counts, n)
		return nil
	}
	maximum, err := e.petMaxStar(id)
	if err != nil {
		return err
	}
	original := n
	if Get(r, Key(1071, id)) == 0 {
		r.Set(Key(1071, id), true)
		r.Set(Key(2071, id), 1)
		r.Set(Key(3071, id), 0)
		n--
	}
	r.Set(Key(2005, id), Get(r, Key(2005, id))+original)
	if n > 0 && Get(r, Key(3071, id)) >= maximum {
		count := pet.N("replace_count")
		if count <= 0 || n > 9007199254740991/count {
			return Deny("pet replacement overflow")
		}
		if err = e.Grant(r, a, 110239, n*count); err != nil {
			return err
		}
		if original > n {
			a.IDs = append(a.IDs, Key(13005, id))
			a.Counts = append(a.Counts, original-n)
		}
		return nil
	}
	r.Set(Key(13005, id), Get(r, Key(13005, id))+n)
	a.IDs = append(a.IDs, Key(13005, id))
	a.Counts = append(a.Counts, original)
	return nil
}
