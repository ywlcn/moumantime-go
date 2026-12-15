package gameplay

import "shiguang/pkg/storage"

func (e *Engine) MergeItem(r *storage.Role, id, count int64) (*Award, error) {
	row := e.Config.Get("ItemMerge", id)
	if row == nil || count < 1 || count > maxConsumableCount || (row.N("max_count") > 0 && count > row.N("max_count")) || row.N("need_count") <= 0 || row.N("need_count") > 9007199254740991/count {
		return nil, Deny("invalid item merge")
	}
	if err := Spend(r, row.N("need_item"), row.N("need_count")*count); err != nil {
		return nil, err
	}
	a := NewAward()
	return a, e.Grant(r, a, id, count)
}
