package gameplay

import "shiguang/pkg/storage"

func (e *Engine) wonderEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	return e.cachedEffects(r, "fx:wonder", e.collectWonderEffects, apply)
}

func (e *Engine) collectWonderEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 157)) == 0 {
		return nil
	}
	for _, row := range e.Config.Tables["Wonder"] {
		if Get(r, Key(16095, row.N("tid"))) == 0 {
			continue
		}
		for _, raw := range row.A("skill_list") {
			id := number(raw)
			skill := e.Config.Get("Skill", id)
			if skill == nil {
				return Deny("missing wonder skill")
			}
			v, err := e.SkillValue(id, 1)
			if err != nil {
				return err
			}
			if err = apply(skill.N("effect"), skill.N("effect_arg"), v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) wonderMarketBonus(r *storage.Role) (int64, error) {
	var n int64
	err := e.wonderEffects(r, func(effect, arg, v int64) error {
		if effect == 7002 {
			n += v
		}
		return nil
	})
	return n, err
}

func (e *Engine) wonderPower(r *storage.Role) int64 {
	var n int64
	if Get(r, Key(2004, 157)) == 0 {
		return 0
	}
	for _, row := range e.Config.Tables["Wonder"] {
		if Get(r, Key(16095, row.N("tid"))) > 0 {
			n += row.N("add_power")
		}
	}
	return n
}

func (e *Engine) BuildWonder(r *storage.Role, id int64) error {
	if Get(r, Key(2004, 157)) == 0 {
		return Deny("wonder locked")
	}
	row := e.Config.Get("Wonder", id)
	if row == nil || Get(r, Key(16095, id)) != 0 {
		return Deny("wonder already built or unknown")
	}
	found := false
	var previous int64
	for _, x := range e.Config.Tables["Wonder"] {
		if x.N("tid") == id {
			found = true
			break
		}
		previous = x.N("tid")
	}
	if !found || previous != 0 && Get(r, Key(16095, previous)) == 0 {
		return Deny("previous wonder required")
	}
	if row.N("cost_count") <= 0 || row.N("add_popularity") < 0 {
		return Deny("invalid wonder configuration")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	// Settle existing trade rounds before the new source changes future income.
	if Get(r, Key(2004, 998)) > 0 {
		if _, err := e.Trade(r, "settleBeforeWonder", nil); err != nil {
			return err
		}
	}
	if err := Spend(r, row.N("cost_item"), row.N("cost_count")); err != nil {
		return err
	}
	if Get(r, 6095) > 9007199254740991-row.N("add_popularity") {
		return Deny("wonder popularity overflow")
	}
	r.Set(6095, Get(r, 6095)+row.N("add_popularity"))
	r.Set(Key(16095, id), true)
	if Get(r, Key(2004, 998)) > 0 {
		if _, err := e.Trade(r, "settle", nil); err != nil {
			return err
		}
	}
	return nil
}
