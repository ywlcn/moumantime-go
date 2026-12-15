package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// SongTaskSync starts the ordered cfg556 task chain once. It never trusts the
// client task_can_finish flag: current holdings and counters remain authoritative.
func (e *Engine) SongTaskSync(r *storage.Role) error {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil
	}
	if state(r)["song:task:initialized"] == 0 {
		if Get(r, 27164) == 0 {
			r.Set(27164, 1)
		}
		state(r)["song:task:initialized"] = 1
	}
	row := e.Config.Get("SongTask", Get(r, 27164))
	r.Set(85164, max(0, Get(r, 27164)-1))
	if row == nil {
		r.Set(29164, false)
		r.Set(84164, 0)
		return nil
	}
	value, err := e.Value(r, row["need_con"])
	if err != nil {
		return err
	}
	done, err := e.Check(r, row["need_con"], Get(r, 28164))
	if err != nil {
		return err
	}
	_, args := Args(row["need_con"])
	target := int64(1)
	if len(args) > 0 {
		target = gameconfig.Number(args[0])
	}
	if e.Config.Get("SongTaskType", row.N("type")).B("hide_value") {
		value = 0
		if done {
			value = 1
		}
		target = 1
	} else {
		value = max(0, value-Get(r, 28164))
	}
	r.Set(84164, min(value, target))
	r.Set(29164, done)
	return nil
}

func (e *Engine) SongTask(r *storage.Role, finish bool) (any, error) {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil, Deny("song task locked")
	}
	copyRole := *r
	detachRoleCache(&copyRole)
	copyRole.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		copyRole.Attributes[k] = v
	}
	copyRole.State = map[string]int64{}
	for k, v := range r.State {
		copyRole.State[k] = v
	}
	out, err := e.songTask(&copyRole, finish)
	if err != nil {
		return nil, err
	}
	*r = copyRole
	return out, nil
}

func (e *Engine) songTask(r *storage.Role, finish bool) (any, error) {
	if err := e.SongTaskSync(r); err != nil {
		return nil, err
	}
	row := e.Config.Get("SongTask", Get(r, 27164))
	if row == nil || Get(r, 29164) == 0 {
		return nil, Deny("song task incomplete")
	}
	if !finish {
		return map[string]any{}, nil
	}
	items, counts := row.A("award_item"), row.A("award_value")
	if len(items) == 0 || len(items) != len(counts) {
		return nil, Deny("song task reward unavailable")
	}
	award := NewAward()
	for i, item := range items {
		n := gameconfig.Number(counts[i])
		if n <= 0 {
			return nil, Deny("invalid song task reward")
		}
		if err := e.Grant(r, award, gameconfig.Number(item), n); err != nil {
			return nil, err
		}
	}
	next := row.N("tid") + 1
	r.Set(27164, next)
	r.Set(28164, 0)
	r.Set(29164, false)
	if task := e.Config.Get("SongTask", next); task != nil && e.Config.Get("SongTaskType", task.N("type")).B("reset_count") {
		v, err := e.Value(r, task["need_con"])
		if err != nil {
			return nil, err
		}
		r.Set(28164, v)
	}
	if err := e.SongTaskSync(r); err != nil {
		return nil, err
	}
	return award, nil
}
