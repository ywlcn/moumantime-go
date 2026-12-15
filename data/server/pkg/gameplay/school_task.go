package gameplay

import "shiguang/pkg/storage"

func (e *Engine) startSchoolTask(r *storage.Role, id int64) error {
	row := e.Config.Get("SchoolTask", id)
	initial := int64(0)
	if row != nil && e.Config.Get("SchoolTaskType", row.N("type")).B("reset_count") {
		var err error
		initial, err = e.Value(r, row["need_con"])
		if err != nil {
			return err
		}
	}
	r.Set(10112, id)
	r.Set(11112, initial)
	r.Set(12112, false)
	e.spawnSchoolMapEvents(r)
	return nil
}

func (e *Engine) SchoolTaskSync(r *storage.Role) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil
	}
	if Get(r, 10112) == 0 {
		if err := e.startSchoolTask(r, 1); err != nil {
			return err
		}
	}
	row := e.Config.Get("SchoolTask", Get(r, 10112))
	if row != nil {
		ok, err := e.Check(r, row["need_con"], Get(r, 11112))
		r.Set(12112, err == nil && ok)
	} else {
		r.Set(12112, false)
	}
	e.spawnSchoolMapEvents(r)
	return nil
}

func (e *Engine) FinishSchoolTasks(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil, Deny("school locked")
	}
	award := NewAward()
	count := 0
	// Claim the consecutive satisfied prefix. A newly started counter task
	// records its current baseline, so past actions cannot satisfy it again.
	for count < len(e.Config.Tables["SchoolTask"]) {
		id := Get(r, 10112)
		row := e.Config.Get("SchoolTask", id)
		if row == nil {
			break
		}
		ok, err := e.Check(r, row["need_con"], Get(r, 11112))
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		if row.N("student_count") != 0 {
			return nil, Deny("unsupported task students")
		}
		if err = e.Grant(r, award, row.N("award_item"), row.N("award_value")); err != nil {
			return nil, err
		}
		if row.N("not_show_award") > 0 && row.N("not_show_award_value") > 0 {
			if err = e.Grant(r, NewAward(), row.N("not_show_award"), row.N("not_show_award_value")); err != nil {
				return nil, err
			}
		}
		if err = e.SchoolTaskHarvest(r, id); err != nil {
			return nil, err
		}
		if err = e.startSchoolTask(r, id+1); err != nil {
			return nil, err
		}
		count++
	}
	if count == 0 {
		return nil, Deny("school task incomplete or finished")
	}
	return map[string]any{"award": award, "finishCount": count}, nil
}
