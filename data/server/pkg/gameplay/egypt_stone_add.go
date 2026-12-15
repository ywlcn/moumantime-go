package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// The original item preview sums floor(seconds/60 * hundredths/minute * n /100)
// independently for each unlocked factory, and grants tribute immediately.
func (e *Engine) UseEgyptStoneAdd(r *storage.Role, id, count int64, arg1, arg2 []int64) (*Award, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	item := e.Config.Get("Item", id)
	params := item.A("effect_param")
	if id != 110271 || item.N("effect") != 25 || len(params) != 1 || gameconfig.Number(params[0]) != 600 || count <= 0 || count > 100000 || len(arg1) > 0 || len(arg2) > 0 {
		return nil, Deny("invalid Egypt tribute acceleration item")
	}
	var amount int64
	for _, row := range e.Config.Tables["StoneConfig"] {
		lv := Get(r, Key(5113, row.N("tid")))
		if lv <= 0 {
			continue
		}
		rate, err := e.CurveValue(row.N("count"), lv)
		if err != nil {
			return nil, err
		}
		if rate <= 0 || rate > 9000000000000000/(10*count) {
			return nil, Deny("invalid Egypt tribute acceleration rate")
		}
		amount += 10 * rate * count / 100
	}
	if amount <= 0 {
		return nil, Deny("Egypt tribute acceleration needs producing factories")
	}
	if err := Spend(r, id, count); err != nil {
		return nil, err
	}
	a := NewAward()
	if err := e.Grant(r, a, 110207, amount); err != nil {
		return nil, err
	}
	return a, nil
}
