package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Age welcome and share buttons both claim the same configured, once-per-age reward.
func (e *Engine) AgeShareAward(r *storage.Role, id int64) (*Award, error) {
	a := NewAward()
	age := e.Config.Get("Age", id)
	if age == nil || id > Get(r, 1007) || Get(r, Key(2007, id)) == 0 {
		return nil, Deny("age not reached")
	}
	if Get(r, Key(9007, id)) != 0 {
		return a, nil
	}
	share := e.Config.Get("Share", age.N("share"))
	if share == nil {
		return nil, Deny("age has no share reward")
	}
	if err := e.GrantPairs(r, a, share.A("awards")); err != nil {
		return nil, err
	}
	r.Set(Key(9007, id), 1)
	return a, nil
}

func (e *Engine) LevelRewards(r *storage.Role, level gameconfig.Row) error {
	items, counts := level.A("reward_item"), level.A("reward_count")
	if len(items) != len(counts) {
		return Deny("invalid leader rewards")
	}
	for i, item := range items {
		if err := e.Grant(r, NewAward(), gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) ageRequirements(r *storage.Role) (gameconfig.Row, []int64, []int64) {
	ageID := e.Config.Get("Leader", Get(r, 5001)).N("leader_age")
	age := e.Config.Get("LeaderAge", ageID)
	var last gameconfig.Row
	for _, level := range e.Config.Tables["Leader"] {
		if level.N("leader_age") == ageID && (last == nil || level.N("tid") > last.N("tid")) {
			last = level
		}
	}
	techs := int64(0)
	for _, tech := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, tech.N("tid"))) > 0 {
			techs++
		}
	}
	return age, []int64{age.N("need_tech"), age.N("need_prod"), age.N("need_mission"), last.N("need_people"), last.N("need_land")}, []int64{techs, Get(r, 14001), max(0, Get(r, 1030)/100-1), Get(r, Key(13005, 100000)), Get(r, Key(13005, 100021))}
}

func (e *Engine) AgeReward(r *storage.Role, id int64) (*Award, error) {
	a := NewAward()
	age, needs, values := e.ageRequirements(r)
	if age == nil || id < 0 || id > 5 {
		return nil, Deny("invalid age reward")
	}
	items, counts := age.A("reward_item"), age.A("reward_count")
	if len(items) != 5 || len(counts) != 5 {
		return nil, Deny("invalid age reward configuration")
	}
	for i := 0; i < 5; i++ {
		tid := int64(i + 1)
		if id != 0 && id != tid {
			continue
		}
		if Get(r, Key(11003, tid)) > 0 || (i < 3 && needs[i] == 0) {
			continue
		}
		if values[i] < needs[i] {
			if id != 0 {
				return nil, Deny("age requirement incomplete")
			}
			continue
		}
		if err := e.Grant(r, a, gameconfig.Number(items[i]), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
		r.Set(Key(11003, tid), 1)
	}
	return a, nil
}

func (e *Engine) AgeUp(r *storage.Role) error {
	level := Get(r, 5001)
	current, next := e.Config.Get("Leader", level), e.Config.Get("Leader", level+1)
	if next == nil || current.N("leader_age") == next.N("leader_age") || level >= e.Config.Constants.N("MAX_LEADER_LV") {
		return Deny("not at an age boundary")
	}
	_, needs, values := e.ageRequirements(r)
	for i, n := range needs {
		if values[i] < n {
			return Deny("age requirement incomplete")
		}
	}
	// Do not discard unclaimed milestone rewards at the boundary.
	if _, err := e.AgeReward(r, 0); err != nil {
		return err
	}
	if err := e.LevelRewards(r, next); err != nil {
		return err
	}
	r.Set(5001, level+1)
	r.Set(18001, e.Sec())
	for i := int64(1); i <= 5; i++ {
		r.Set(Key(11003, i), 0)
		r.Set(Key(2003, i), 0)
	}
	age := next.N("leader_age") / 100
	if age > Get(r, 1007) {
		r.Set(1007, age)
		r.Set(Key(2007, age), 1)
		r.Set(Key(6007, age), e.Sec())
	}
	return nil
}
