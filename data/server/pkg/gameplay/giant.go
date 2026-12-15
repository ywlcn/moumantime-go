package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// CurveValue mirrors client comLvUtil.getValue. All values remain within JS safe integers.
func (e *Engine) CurveValue(id, level int64) (int64, error) {
	row := e.Config.Get("ComLv", id)
	if row == nil {
		return 0, Deny("unknown level curve")
	}
	xs, ys := row.A("arg1s"), row.A("arg2s")
	if len(xs) == 0 || len(ys) == 0 {
		return 0, Deny("empty level curve")
	}
	index := int64(-1)
	switch row.N("type") {
	case 0:
		index = level - 1
		if gameconfig.Number(xs[0]) == 0 {
			index = level
		}
	case 1:
		for i, x := range xs {
			if gameconfig.Number(x) <= level {
				index = int64(i)
			}
		}
	case 2:
		if level <= 0 {
			return 0, nil
		}
		base, step := gameconfig.Number(xs[0]), gameconfig.Number(ys[0])
		if base < 0 || step < 0 || level > 9007199254740991/max(int64(1), step) {
			return 0, Deny("invalid arithmetic curve")
		}
		value := base + step*(level-1)
		if value > 9007199254740991 {
			return 0, Deny("curve overflow")
		}
		return value, nil
	case 3:
		index = level - 1
		if index >= int64(len(ys)) {
			index = int64(len(ys)) - 1
		}
	case 4:
		for i, x := range xs {
			if gameconfig.Number(x) == level {
				index = int64(i)
				break
			}
		}
	default:
		return 0, Deny("unsupported level curve")
	}
	if index < 0 || index >= int64(len(ys)) {
		return 0, nil
	}
	return gameconfig.Number(ys[index]), nil
}
func (e *Engine) GiantUnlock(r *storage.Role, id int64) error {
	row := e.Config.Get("Giant", id)
	if row == nil {
		return Deny("unknown giant")
	}
	if Get(r, Key(1022, id)) > 0 {
		return nil
	}
	if row.N("debris_count") <= 0 {
		return Deny("invalid giant unlock cost")
	}
	if err := Spend(r, row.N("debris"), row.N("debris_count")); err != nil {
		return err
	}
	r.Set(Key(1022, id), 1)
	r.Set(Key(2022, id), 1)
	r.Set(Key(8022, id), 0)
	return nil
}
func (e *Engine) GiantLevel(r *storage.Role, id, count int64) error {
	if e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 || count < 1 || count > 100 {
		return Deny("invalid giant level request")
	}
	lv := Get(r, Key(2022, id))
	limit := e.Config.Get("GiantBreakThrough", Get(r, Key(3022, id))).N("need_level")
	if lv+count > limit {
		return Deny("giant breakthrough required")
	}
	cost := int64(0)
	for i := int64(0); i < count; i++ {
		v, err := e.CurveValue(e.Config.Constants.N("GIANT_LV_COST"), lv+i)
		if err != nil {
			return err
		}
		if v <= 0 || cost > 9007199254740991-v {
			return Deny("invalid giant level cost")
		}
		cost += v
	}
	if err := Spend(r, e.Config.Constants.N("GIANT_LV_COST_ITEM"), cost); err != nil {
		return err
	}
	r.Set(Key(2022, id), lv+count)
	r.Set(15022, Get(r, 15022)+count)
	return nil
}
func (e *Engine) GiantBreak(r *storage.Role, id int64) error {
	if e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 {
		return Deny("giant not unlocked")
	}
	lv := Get(r, Key(3022, id))
	row := e.Config.Get("GiantBreakThrough", lv)
	if row == nil || e.Config.Get("GiantBreakThrough", lv+1) == nil {
		return Deny("giant breakthrough limit")
	}
	era := e.Config.Get("LeaderAge", row.N("age")).N("age")
	// The first cap is level 20, but the configured era is only reached after
	// later chapters. Those chapters cannot be cleared while giants stay at 20.
	ageReady := Get(r, Key(2007, era)) > 0 || lv == 0
	if Get(r, Key(2022, id)) < row.N("need_level") || !ageReady {
		return Deny("giant breakthrough conditions not met")
	}
	items, costs := row.A("cost_item"), row.A("cost_count")
	if len(items) != len(costs) {
		return Deny("invalid breakthrough costs")
	}
	for i, item := range items {
		if err := Spend(r, gameconfig.Number(item), gameconfig.Number(costs[i])); err != nil {
			return err
		}
	}
	r.Set(Key(3022, id), lv+1)
	r.Set(17022, Get(r, 17022)+1)
	return nil
}
func (e *Engine) GiantShare(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("Giant", id)
	if row == nil || Get(r, Key(1022, id)) == 0 {
		return nil, Deny("giant not unlocked")
	}
	a := NewAward()
	if Get(r, Key(16022, id)) > 0 {
		return a, nil
	}
	share := e.Config.Get("Share", row.N("share"))
	if share == nil {
		return nil, Deny("giant has no share reward")
	}
	if err := e.GrantPairs(r, a, share.A("awards")); err != nil {
		return nil, err
	}
	r.Set(Key(16022, id), 1)
	return a, nil
}

func (e *Engine) GiantStarUp(r *storage.Role, id int64, useAny bool) error {
	giant := e.Config.Get("Giant", id)
	star := Get(r, Key(8022, id))
	if giant == nil || Get(r, Key(1022, id)) == 0 || star >= e.Config.Constants.N("GIANT_MAX_STAR") {
		return Deny("giant star unavailable")
	}
	var effect, highest gameconfig.Row
	for _, row := range e.Config.Tables["GiantEffect"] {
		if row.N("giant") != id {
			continue
		}
		if effect == nil || row.N("tid") == Get(r, Key(27022, id)) {
			effect = row
		}
		if highest == nil || row.N("quality") > highest.N("quality") {
			highest = row
		}
	}
	cost := int64(0)
	for _, row := range e.Config.Tables["GiantStarAdd"] {
		if row.N("quality") == effect.N("quality") && row.N("star") == star {
			cost = row.N("debris_count")
			break
		}
	}
	if cost <= 0 {
		return Deny("missing giant star cost")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	owned := Get(r, Key(13005, giant.N("debris")))
	specific := cost
	if useAny && owned < cost {
		anyID := map[int64]int64{3: 300001, 4: 300002, 5: 300003, 6: 300005}[highest.N("quality")]
		if highest.N("quality") == 5 && highest.B("is_rare") {
			anyID = 300004
		}
		if anyID == 0 {
			return Deny("unknown universal fragment")
		}
		if err := Spend(r, anyID, cost-owned); err != nil {
			return err
		}
		specific = owned
	}
	if err := Spend(r, giant.N("debris"), specific); err != nil {
		return err
	}
	r.Set(Key(8022, id), star+1)
	return nil
}
