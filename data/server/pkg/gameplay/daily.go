package gameplay

import "shiguang/pkg/storage"

// This compatibility server uses Asia/Shanghai midnight, independent of host TZ.
// The client's config does not specify a backend daily reset timezone.
func (e *Engine) ResetDaily(r *storage.Role) {
	day := (e.Sec() + 8*3600) / 86400
	previous, exists := state(r)["daily:day"]
	if exists && day <= previous {
		return
	}
	state(r)["daily:day"] = day
	r.Set(1003, 0)
	r.Set(Key(13005, 101055), 0)
	for _, box := range e.Config.Tables["DailyTaskBox"] {
		r.Set(Key(32010, box.N("tid")), 0)
	}
	for _, task := range e.Config.Tables["ComTask"] {
		if task.N("lib") != 1 {
			continue
		}
		id := task.N("tid")
		r.Set(Key(27010, id), 0)
		value, err := e.Value(r, task["need_con"])
		kind, _ := Args(task["need_con"])
		if err == nil && e.Config.Get("Con", kind)["ret"] != "bool" {
			r.Set(Key(26010, id), value)
		} else {
			r.Set(Key(26010, id), 0)
		}
	}
}

func (e *Engine) DailyBox(r *storage.Role) (*Award, error) {
	a := NewAward()
	if Get(r, Key(2004, 406)) == 0 {
		return nil, Deny("daily tasks locked")
	}
	// Request contains no box ID: collect all currently eligible, unclaimed boxes.
	for _, box := range e.Config.Tables["DailyTaskBox"] {
		id := box.N("tid")
		if Get(r, Key(32010, id)) > 0 || Get(r, Key(13005, 101055)) < box.N("need_value") {
			continue
		}
		if err := e.GrantPairs(r, a, box.A("award")); err != nil {
			return nil, err
		}
		r.Set(Key(32010, id), 1)
	}
	return a, nil
}

func (e *Engine) DayReward(r *storage.Role) (*Award, error) {
	a := NewAward()
	age := e.Config.Get("LeaderAge", e.Config.Get("Leader", Get(r, 5001)).N("leader_age"))
	target := age.N("day_reward")
	received := Get(r, 1003)
	if target <= received {
		return a, nil
	}
	if err := e.Grant(r, a, 101000, target-received); err != nil {
		return nil, err
	}
	r.Set(1003, target)
	return a, nil
}
