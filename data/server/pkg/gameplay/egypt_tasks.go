package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) egyptTaskState(r *storage.Role) (gameconfig.Row, int64, bool, error) {
	row := e.Config.Get("EgyptTask", Get(r, 10113))
	if row == nil {
		return nil, 0, false, nil
	}
	value, err := e.Value(r, row["need_con"])
	if err != nil {
		return row, 0, false, err
	}
	initial := Get(r, 11113)
	done, err := e.Check(r, row["need_con"], initial)
	return row, max(0, value-initial), done, err
}

func (e *Engine) egyptProjectTask(r *storage.Role) error {
	_, value, done, err := e.egyptTaskState(r)
	if err != nil && !IsRefusal(err) {
		return err
	}
	r.Set(22113, value)
	r.Set(12113, done && err == nil)
	r.Set(53113, max(0, Get(r, 10113)-1))
	return nil
}

func (e *Engine) SetEgyptTaskFull(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row, _, done, err := e.egyptTaskState(r)
	if err != nil {
		return err
	}
	if row == nil || !done {
		return Deny("Egypt task incomplete")
	}
	r.Set(12113, true)
	return nil
}

func (e *Engine) FinishEgyptTask(r *storage.Role) (*Award, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	row, _, done, err := e.egyptTaskState(r)
	if err != nil {
		return nil, err
	}
	if row == nil || !done {
		return nil, Deny("Egypt task incomplete")
	}
	if row.N("event") != 0 {
		return nil, Deny("unsupported Egypt task event")
	}
	a := NewAward()
	if err = e.egyptGrantArrays(r, a, row.A("award_item"), row.A("award_value")); err != nil {
		return nil, err
	}
	next := row.N("tid") + 1
	r.Set(10113, next)
	r.Set(11113, 0)
	r.Set(12113, false)
	if task := e.Config.Get("EgyptTask", next); task != nil && e.Config.Get("EgyptTaskType", task.N("type")).B("reset_count") {
		value, err := e.Value(r, task["need_con"])
		if err != nil {
			return nil, err
		}
		r.Set(11113, value)
	}
	return a, e.egyptProjectTask(r)
}

func (e *Engine) egyptGrantArrays(r *storage.Role, a *Award, items, counts []any) error {
	if len(items) != len(counts) {
		return Deny("Egypt award mismatch")
	}
	for i, id := range items {
		count := gameconfig.Number(counts[i])
		if count < 0 {
			return Deny("negative Egypt award")
		}
		if count > 0 {
			if err := e.Grant(r, a, gameconfig.Number(id), count); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) ClaimEgyptStep(r *storage.Role, ids []int64) (*Award, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > 30 {
		return nil, Deny("invalid Egypt step reward list")
	}
	a := NewAward()
	seen := map[int64]bool{}
	for _, id := range ids {
		row := e.Config.Get("EgyptStepNeed", id)
		if row == nil || row.N("step") > Get(r, 1113) || seen[id] {
			return nil, Deny("invalid Egypt step reward")
		}
		seen[id] = true
		if Get(r, Key(2113, id)) > 0 {
			continue
		}
		if err := e.Require(r, row["step_cons"], 0); err != nil {
			return nil, err
		}
		if err := e.egyptGrantArrays(r, a, row.A("award_item"), row.A("award_count")); err != nil {
			return nil, err
		}
		r.Set(Key(2113, id), true)
	}
	return a, nil
}

func (e *Engine) StepEgypt(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	step := Get(r, 1113)
	if e.Config.Get("EgyptStep", step+1) == nil {
		return Deny("Egypt final age reached")
	}
	for _, row := range e.Config.Tables["EgyptStepNeed"] {
		if row.N("step") == step {
			if err := e.Require(r, row["step_cons"], 0); err != nil {
				return err
			}
		}
	}
	r.Set(1113, step+1)
	return e.EgyptSync(r)
}
