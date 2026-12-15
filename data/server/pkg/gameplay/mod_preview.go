package gameplay

import "shiguang/pkg/storage"

func (e *Engine) ModPreviewReward(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("ModPreview", id)
	if row == nil || Get(r, Key(2004, id)) == 0 {
		return nil, Deny("module preview locked")
	}
	if Get(r, Key(3004, id)) != 0 {
		return nil, Deny("module preview already claimed")
	}
	var claimed int64
	for _, entry := range e.Config.Tables["ModPreview"] {
		if Get(r, Key(3004, entry.N("tid"))) != 0 {
			claimed++
		}
	}
	if claimed < row.N("get_count") {
		return nil, Deny("module preview prerequisites incomplete")
	}
	a := NewAward()
	if err := e.Grant(r, a, 101000, row.N("reward_count")); err != nil {
		return nil, err
	}
	r.Set(Key(3004, id), 1)
	return a, nil
}
