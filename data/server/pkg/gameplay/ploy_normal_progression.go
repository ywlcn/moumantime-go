package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type PloyDrawResult struct {
	DrawRet []int64 `json:"drawRet" msgpack:"drawRet"`
	Recycle []int64 `json:"recycle" msgpack:"recycle"`
}

func (e *Engine) PloyDaily(r *storage.Role) {
	if Get(r, Key(2004, 5005)) == 0 {
		return
	}
	if Get(r, 15122) == 0 {
		r.Set(15122, 1)
	}
	day := (e.Sec() + 28800) / 86400
	if state(r)["ploy:day"] != day {
		state(r)["ploy:day"] = day
		r.Set(6122, 0)
	}
}
func (e *Engine) ployDeduceRow(quality, level int64) gameconfig.Row {
	for _, row := range e.Config.Tables["PloyDeduce"] {
		if row.N("quality") == quality && row.N("deduce_lv") == level {
			return row
		}
	}
	return nil
}
func (e *Engine) PloyDraw(r *storage.Role, count int64, ad bool) (*PloyDrawResult, error) {
	if Get(r, Key(2004, 5005)) == 0 || (count != 1 && count != e.Config.Constants.N("PLOY_DRAW_BATCH_CNT")) {
		return nil, Deny("invalid strategy draw")
	}
	e.PloyDaily(r)
	if count > 1 && Get(r, 4122) < e.Config.Constants.N("PLOY_DRAW_TEN_CONDITION_COUNT") {
		return nil, Deny("strategy batch draw locked")
	}
	if ad {
		if count != 1 || Get(r, 6122) >= e.Config.Constants.N("PLOY_DRAW_AD_CNT") {
			return nil, Deny("strategy free draw limit")
		}
		r.Set(6122, Get(r, 6122)+1)
	} else if err := Spend(r, e.Config.Constants.N("PLOY_DRAW_COST_ID"), count*e.Config.Constants.N("PLOY_DRAW_COST_COUNT")); err != nil {
		return nil, err
	}
	if Get(r, 4122) > 9007199254740991-count {
		return nil, Deny("strategy draw count overflow")
	}
	out := &PloyDrawResult{DrawRet: []int64{}, Recycle: []int64{}}
	period := e.Config.Constants.N("PLOY_DRAW_PROTECT_CNT")
	if period < 1 {
		return nil, Deny("invalid strategy draw guarantee")
	}
	for i := int64(0); i < count; i++ {
		number := Get(r, 4122) + 1
		ids, weights := []int64{}, []int64{}
		for _, row := range e.Config.Tables["Ploy"] {
			id := row.N("tid")
			if !e.ployNormal(id) || row.N("weight") <= 0 || (number%period == 0 && e.Config.Get("Item", id).N("quality") < 5) {
				continue
			}
			ids = append(ids, id)
			weights = append(weights, row.N("weight"))
		}
		index, err := bookRoll(weights)
		if err != nil {
			return nil, err
		}
		id := ids[index]
		out.DrawRet = append(out.DrawRet, id)
		quality := e.Config.Get("Item", id).N("quality")
		if Get(r, Key(16122, id)) >= e.Config.Constants.N("PLOY_DEDUCE_BEGIN_LV") && e.ployDeduceRow(quality, Get(r, Key(23122, id))+1) == nil {
			rates := e.Config.Constants.A("PLOY_QUALITY_CONVERT_RATE")
			if quality < 2 || quality-2 >= int64(len(rates)) {
				return nil, Deny("invalid strategy recycle quality")
			}
			if err := e.Grant(r, NewAward(), e.Config.Constants.N("PLOY_QUALITY_CONVERT_ITEM_ID"), gameconfig.Number(rates[quality-2])); err != nil {
				return nil, err
			}
			out.Recycle = append(out.Recycle, id)
		} else if err := e.GrantPloy(r, NewAward(), id, 1); err != nil {
			return nil, err
		}
		r.Set(4122, number)
		if quality >= 5 {
			r.Set(5122, number)
		}
	}
	if err := e.astrologyTaskEvent(r, 356, count); err != nil {
		return nil, err
	}
	return out, nil
}
func (e *Engine) PloyDeduce(r *storage.Role, id int64) error {
	if Get(r, Key(2004, 5005)) == 0 || !e.ployNormal(id) || Get(r, Key(16122, id)) < e.Config.Constants.N("PLOY_DEDUCE_BEGIN_LV") {
		return Deny("strategy deduction locked")
	}
	next := e.ployDeduceRow(e.Config.Get("Item", id).N("quality"), Get(r, Key(23122, id))+1)
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	old := Get(r, Key(16122, id))
	if next == nil || next.N("cost") <= 0 || p[id][1] < next.N("cost") || p[id][old] != 1 {
		return Deny("strategy deduction materials or level unavailable")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	p[id][1] -= next.N("cost")
	if next.N("ploy_lv") != old {
		if next.N("ploy_lv") < old || next.N("ploy_lv") > e.Config.Constants.N("PLOY_SKILL_MAX_LEVEL") {
			return Deny("invalid strategy deduction level")
		}
		delete(p[id], old)
		p[id][next.N("ploy_lv")] = 1
	}
	r.Set(Key(23122, id), next.N("deduce_lv"))
	e.ployProject(r, p)
	return writePrivate(r, PloyKey, p)
}
func (e *Engine) PloyIllustrate(r *storage.Role, id, target int64) error {
	row := e.Config.Get("PloyIllustrate", id)
	if Get(r, Key(2004, 5005)) == 0 || row == nil || target != Get(r, Key(1122, id))+1 || target < 1 || target > e.Config.Constants.N("PLOY_ILLUSTRATE_MAX_LEVEL") {
		return Deny("strategy collection level unavailable")
	}
	if len(row.A("combine")) == 0 {
		return Deny("invalid strategy collection")
	}
	for _, raw := range row.A("combine") {
		if Get(r, Key(16122, gameconfig.Number(raw))) < target {
			return Deny("strategy collection incomplete")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(1122, id), target)
	return nil
}
func (e *Engine) PloyResonance(r *storage.Role) error {
	if Get(r, Key(2004, 5005)) == 0 {
		return Deny("strategies locked")
	}
	e.PloyDaily(r)
	lv := Get(r, 15122)
	row := e.Config.Get("PloyResonance", lv)
	next := e.Config.Get("PloyResonance", lv+1)
	if row == nil || next == nil || lv >= e.Config.Constants.N("PLOY_RESONANCE_MAX_LEVEL") {
		return Deny("strategy resonance maximum")
	}
	for _, slot := range e.Config.Tables["PloySmallType"] {
		if Get(r, Key(14122, slot.N("tid"))) < row.N("slotLevel") {
			return Deny("strategy study levels insufficient")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(15122, lv+1)
	return nil
}
func (e *Engine) PloyMigrateDeduce(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 5005)) == 0 {
		return nil, Deny("strategies locked")
	}
	a := NewAward()
	if state(r)["ploy:deduce-migration"] != 0 {
		return a, nil
	}
	p, err := ployRead(r)
	if err != nil {
		return nil, err
	}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	for id, levels := range p {
		if !e.ployNormal(id) {
			continue
		}
		before := levels[1]
		if err := e.ployCollapse(levels); err != nil {
			return nil, err
		}
		if n := levels[1] - before; n > 0 {
			a.IDs = append(a.IDs, Key(13005, id))
			a.Counts = append(a.Counts, n)
		}
	}
	e.ployProject(r, p)
	state(r)["ploy:deduce-migration"] = 1
	return a, writePrivate(r, PloyKey, p)
}
