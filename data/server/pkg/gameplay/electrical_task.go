package gameplay

import "shiguang/pkg/storage"

func (e *Engine) FinishElectricalTask(r *storage.Role) error {
	if Get(r, Key(2004, 5059)) == 0 {
		return Deny("electrical tasks locked")
	}
	last := Get(r, 11007)
	rows := e.Config.Tables["ElectricalTask"]
	pos := -1
	if last != 0 {
		for i, row := range rows {
			if row.N("tid") == last {
				pos = i
				break
			}
		}
		if pos < 0 {
			return Deny("unknown electrical task progress")
		}
	}
	if pos+1 >= len(rows) {
		return Deny("electrical tasks complete")
	}
	next := rows[pos+1]
	if pos >= 0 && rows[pos].N("step") != next.N("step") && Get(r, Key(12007, rows[pos].N("step"))) == 0 {
		return Deny("claim electrical stage reward first")
	}
	if err := Spend(r, next.N("cost_item"), next.N("cost_count")); err != nil {
		return err
	}
	r.Set(11007, next.N("tid"))
	return nil
}

func (e *Engine) ClaimElectricalTask(r *storage.Role, step int64) (*Award, error) {
	row := e.Config.Get("ElectricalTaskReward", step)
	if row == nil || Get(r, Key(2004, 5059)) == 0 {
		return nil, Deny("electrical stage locked")
	}
	a := NewAward()
	if Get(r, Key(12007, step)) != 0 {
		return a, nil
	}
	last, seen := int64(0), false
	for _, task := range e.Config.Tables["ElectricalTask"] {
		if task.N("step") == step {
			last = task.N("tid")
			seen = true
		}
	}
	if !seen || Get(r, 11007) < last {
		return nil, Deny("electrical stage incomplete")
	}
	if err := e.Grant(r, a, row.N("item"), row.N("count")); err != nil {
		return nil, err
	}
	r.Set(Key(12007, step), 1)
	return a, nil
}
