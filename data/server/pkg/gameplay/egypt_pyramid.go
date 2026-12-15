package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) requireEgyptPyramid(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	if Get(r, Key(20113, 812)) == 0 || Get(r, Key(20113, 813)) == 0 {
		return Deny("Egypt pyramid building locked")
	}
	return nil
}

func (e *Engine) egyptPyramidTotal(r *storage.Role) int64 {
	var total int64
	for _, row := range e.Config.Tables["EgyptPyramid"] {
		total += Get(r, Key(7113, row.N("tid")))
	}
	return total
}

func (e *Engine) egyptCurrentPyramid(r *storage.Role) int64 {
	var id int64
	for _, row := range e.Config.Tables["EgyptPyramid"] {
		id = row.N("tid")
		if Get(r, Key(7113, id)) < row.N("max_count") {
			return id
		}
	}
	return id
}

// Original pyramid layers are descending squares, with total sum(i*i).
func EgyptPyramidFloorRemaining(maximum, built int64) int64 {
	var layers, total int64
	for total < maximum && layers < 1000 {
		layers++
		total += layers * layers
	}
	if total != maximum || built < 0 || built >= maximum {
		return 0
	}
	for layer := layers; layer > 0; layer-- {
		size := layer * layer
		if built <= size {
			if built == size {
				return (layer - 1) * (layer - 1)
			}
			return size - built
		}
		built -= size
	}
	return 0
}

func (e *Engine) BuildEgyptPyramid(r *storage.Role, id, count int64) error {
	if err := e.requireEgyptPyramid(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptPyramid", id)
	built := Get(r, Key(7113, id))
	if row == nil || count <= 0 || built < 0 || built > row.N("max_count") || count > row.N("max_count")-built {
		return Deny("invalid Egypt pyramid build count")
	}
	if pre := row.N("pre"); pre > 0 && Get(r, Key(7113, pre)) < e.Config.Get("EgyptPyramid", pre).N("max_count") {
		return Deny("previous Egypt pyramid incomplete")
	}
	if count > 1 && (e.egyptPyramidTotal(r) < e.Config.Constants.N("EGYPT_PYRAMID_BUILD_TEN_UNLOCK") || count > EgyptPyramidFloorRemaining(row.N("max_count"), built)) {
		return Deny("Egypt pyramid batch locked or crosses layer")
	}
	if err := Spend(r, 110206, count); err != nil {
		return err
	}
	r.Set(Key(7113, id), built+count)
	return e.EgyptSync(r)
}

func (e *Engine) ClaimEgyptPyramidAward(r *storage.Role, ids []int64) (*Award, error) {
	if err := e.requireEgyptPyramid(r); err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, Deny("invalid Egypt pyramid award list")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		row := e.Config.Get("EgyptPyramidAchieve", id)
		if row == nil || seen[id] || Get(r, Key(7113, row.N("pyramid"))) < row.N("build_count") {
			return nil, Deny("Egypt pyramid award locked or duplicated")
		}
		seen[id] = true
	}
	a := NewAward()
	for _, id := range ids {
		if Get(r, Key(8113, id)) > 0 {
			continue
		}
		row := e.Config.Get("EgyptPyramidAchieve", id)
		if err := e.egyptGrantArrays(r, a, row.A("award_item"), row.A("award_count")); err != nil {
			return nil, err
		}
		r.Set(Key(8113, id), true)
	}
	return a, nil
}

func (e *Engine) LevelEgyptPyramidPray(r *storage.Role) error {
	if err := e.requireEgyptPyramid(r); err != nil {
		return err
	}
	lv := Get(r, 43113)
	row := e.Config.Get("EgyptPyramidPray", lv)
	if row == nil || e.Config.Get("EgyptPyramidPray", lv+1) == nil {
		return Deny("Egypt pyramid blessing maximum")
	}
	if e.egyptPyramidTotal(r) < row.N("buildCount") {
		return Deny("Egypt pyramid blessing progress insufficient")
	}
	if err := e.egyptPyramidEffectsAt(lv+1, func(int64, int64, int64) error { return nil }); err != nil {
		return err
	}
	r.Set(43113, lv+1)
	return e.EgyptSync(r)
}

func (e *Engine) egyptPyramidEffectsAt(lv int64, apply func(int64, int64, int64) error) error {
	if lv == 0 {
		return nil
	}
	row := e.Config.Get("EgyptPyramidPray", lv)
	ids, levels := e.Config.Constants.A("EGYPT_PYRAMID_PRAY_SKILL"), row.A("skill_lv")
	if row == nil || len(ids) != 8 || len(ids) != len(levels) {
		return Deny("Egypt pyramid blessing configuration invalid")
	}
	for i, raw := range ids {
		id, level := gameconfig.Number(raw), gameconfig.Number(levels[i])
		skill := e.Config.Get("Skill", id)
		if id != int64(206003+i) || skill == nil || (skill.N("effect") != 1013 && skill.N("effect") != 1113) || skill.N("effect_arg") != int64(i/2+1) {
			return Deny("unsupported Egypt pyramid blessing skill")
		}
		if level <= 0 {
			continue
		}
		value, err := e.SkillValue(id, level)
		if err != nil {
			return err
		}
		if err = apply(skill.N("effect"), skill.N("effect_arg"), value); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) EgyptPyramidSync(r *storage.Role) error {
	lv := Get(r, 43113)
	row := e.Config.Get("EgyptPyramidPray", lv)
	r.Set(85116, Get(r, Key(20113, 812)) > 0 && Get(r, Key(20113, 813)) > 0 && row != nil && e.Config.Get("EgyptPyramidPray", lv+1) != nil && e.egyptPyramidTotal(r) >= row.N("buildCount"))
	return nil
}

type EgyptAutoPyramidResult struct {
	StartPyramidTid    int64  `json:"startPyramidTid" msgpack:"startPyramidTid"`
	StartPyramidLv     int64  `json:"startPyramidLv" msgpack:"startPyramidLv"`
	EndPyramidTid      int64  `json:"endPyramidTid" msgpack:"endPyramidTid"`
	EndPyramidLv       int64  `json:"endPyramidLv" msgpack:"endPyramidLv"`
	BlessBeforeLv      int64  `json:"blessBeforeLv" msgpack:"blessBeforeLv"`
	BlessAfterLv       int64  `json:"blessAfterLv" msgpack:"blessAfterLv"`
	ConsumedStoneCount int64  `json:"consumedStoneCount" msgpack:"consumedStoneCount"`
	AwardData          *Award `json:"awardData" msgpack:"awardData"`
}

func (e *Engine) AutoBuildEgyptPyramid(r *storage.Role) (*EgyptAutoPyramidResult, error) {
	if err := e.requireEgyptPyramid(r); err != nil {
		return nil, err
	}
	fun := e.Config.Get("ButlerFun", 38)
	kind := e.Config.Get("ButlerType", fun.N("belong"))
	if fun == nil || kind == nil {
		return nil, Deny("Egypt automatic pyramid configuration unavailable")
	}
	if err := e.Require(r, fun["unlock_con"], 0); err != nil {
		return nil, err
	}
	if err := e.Require(r, kind["unlock_con"], 0); err != nil {
		return nil, err
	}
	out := &EgyptAutoPyramidResult{StartPyramidTid: e.egyptCurrentPyramid(r), BlessBeforeLv: Get(r, 43113), AwardData: NewAward()}
	out.StartPyramidLv = Get(r, Key(7113, out.StartPyramidTid))
	remaining := Get(r, Key(13005, 110206))
	for _, row := range e.Config.Tables["EgyptPyramid"] {
		id := row.N("tid")
		built := Get(r, Key(7113, id))
		amount := min(remaining, row.N("max_count")-built)
		if amount < 0 {
			return nil, Deny("invalid persisted Egypt pyramid count")
		}
		if amount == 0 {
			continue
		}
		if pre := row.N("pre"); pre > 0 && Get(r, Key(7113, pre)) < e.Config.Get("EgyptPyramid", pre).N("max_count") {
			return nil, Deny("Egypt automatic pyramid sequence invalid")
		}
		r.Set(Key(7113, id), built+amount)
		remaining -= amount
		out.ConsumedStoneCount += amount
		if remaining == 0 {
			break
		}
	}
	if err := Spend(r, 110206, out.ConsumedStoneCount); err != nil {
		return nil, err
	}
	for _, row := range e.Config.Tables["EgyptPyramidAchieve"] {
		id := row.N("tid")
		if Get(r, Key(8113, id)) == 0 && Get(r, Key(7113, row.N("pyramid"))) >= row.N("build_count") {
			if err := e.egyptGrantArrays(r, out.AwardData, row.A("award_item"), row.A("award_count")); err != nil {
				return nil, err
			}
			r.Set(Key(8113, id), true)
		}
	}
	for {
		lv := Get(r, 43113)
		row := e.Config.Get("EgyptPyramidPray", lv)
		if row == nil || e.Config.Get("EgyptPyramidPray", lv+1) == nil || e.egyptPyramidTotal(r) < row.N("buildCount") {
			break
		}
		if err := e.egyptPyramidEffectsAt(lv+1, func(int64, int64, int64) error { return nil }); err != nil {
			return nil, err
		}
		r.Set(43113, lv+1)
	}
	out.EndPyramidTid = e.egyptCurrentPyramid(r)
	out.EndPyramidLv = Get(r, Key(7113, out.EndPyramidTid))
	out.BlessAfterLv = Get(r, 43113)
	return out, e.EgyptSync(r)
}
