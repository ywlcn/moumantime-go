package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// WonderAchievementReward consumes the original need_con and direct Award shape.
func (e *Engine) WonderAchievementReward(r *storage.Role, id int64) (*Award, error) {
	if Get(r, Key(2004, 157)) == 0 {
		return nil, Deny("wonder module locked")
	}
	row := e.Config.Get("WonderAchievement", id)
	if row == nil || Get(r, Key(9095, id)) != 0 {
		return nil, Deny("wonder achievement unavailable")
	}
	if err := e.Require(r, row.A("need_con"), 0); err != nil {
		return nil, err
	}
	ids, counts := row.A("reward_item"), row.A("reward_count")
	if len(ids) == 0 || len(ids) != len(counts) {
		return nil, Deny("invalid wonder achievement rewards")
	}
	award := NewAward()
	for i, raw := range ids {
		if err := e.Grant(r, award, gameconfig.Number(raw), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	r.Set(Key(9095, id), true)
	return award, nil
}

func (e *Engine) WonderPopularityLevelUp(r *storage.Role) error {
	if Get(r, Key(2004, 157)) == 0 {
		return Deny("wonder module locked")
	}
	level := Get(r, 7095)
	var current, next gameconfig.Row
	for _, row := range e.Config.Tables["WonderPopularityLv"] {
		if row.N("popularity_lv") == level {
			current = row
		}
		if row.N("popularity_lv") == level+1 {
			next = row
		}
	}
	if current == nil || next == nil {
		return Deny("wonder popularity level unavailable")
	}
	if len(current.A("cons")) == 0 {
		return Deny("missing wonder popularity conditions")
	}
	for _, con := range current.A("cons") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	r.Set(7095, level+1)
	return nil
}
