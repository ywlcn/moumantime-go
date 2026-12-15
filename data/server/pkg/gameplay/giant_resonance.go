package gameplay

import "shiguang/pkg/storage"

func (e *Engine) resonanceExp(r *storage.Role) int64 {
	var total int64
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(3094, id)) > 0 {
			total += row.N("add_resonance_exp")
		}
		total += row.N("star_add_resonance_exp") * Get(r, Key(4094, id))
	}
	return total
}

func (e *Engine) ClaimGiantResonance(r *storage.Role, ids []int64) error {
	if Get(r, Key(2004, 156)) == 0 || len(ids) == 0 || len(ids) > len(e.Config.Tables["Giant"]) {
		return Deny("giant resonance unavailable")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		star := Get(r, Key(8022, id))
		if seen[id] || e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 || star < 0 || (star > 0 && e.Config.Get("GiantStar", star) == nil) || Get(r, Key(4094, id)) > star {
			return Deny("invalid resonance giant")
		}
		seen[id] = true
	}
	for _, id := range ids {
		r.Set(Key(3094, id), 1)
		r.Set(Key(4094, id), Get(r, Key(8022, id)))
	}
	exp := e.resonanceExp(r)
	level := int64(0)
	for _, row := range e.Config.Tables["GiantStarResonanceLevel"] {
		if row.N("need_exp") <= exp {
			level = max(level, row.N("tid"))
		}
	}
	r.Set(1094, level)
	return nil
}

func (e *Engine) ClaimResonanceLevel(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 156)) == 0 {
		return nil, Deny("giant resonance locked")
	}
	next := Get(r, 2094) + 1
	row := e.Config.Get("GiantStarResonanceLevel", next)
	if row == nil || next > Get(r, 1094) || row.N("need_exp") > e.resonanceExp(r) {
		return nil, Deny("resonance reward unavailable")
	}
	a := NewAward()
	if err := e.grantLists(r, a, row.A("reward_item"), row.A("reward_count")); err != nil {
		return nil, err
	}
	r.Set(2094, next)
	return a, nil
}
