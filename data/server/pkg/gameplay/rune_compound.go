package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) runeShapeForCount(count int) (int64, error) {
	choices := []int64{}
	for _, row := range e.Config.Tables["RuneStone"] {
		if len(row.A("shape")) == count {
			choices = append(choices, row.N("tid"))
		}
	}
	if len(choices) == 0 {
		return 0, Deny("rune shape configuration missing")
	}
	index, err := randomBelow(int64(len(choices)))
	if err != nil {
		return 0, err
	}
	return choices[index], nil
}
func runeRemove(d *RuneData, ids []int64) {
	out := make([]RuneStoneInfo, 0, len(d.Stones))
	for _, s := range d.Stones {
		if !runeContains(ids, s.ID) {
			out = append(out, s)
		}
	}
	d.Stones = out
}
func (e *Engine) runeSelect(d *RuneData, ids []int64, want int) ([]RuneStoneInfo, error) {
	if len(ids) != want {
		return nil, Deny("invalid rune material count")
	}
	seen := map[int64]bool{}
	stones := []RuneStoneInfo{}
	for _, id := range ids {
		stone := runeStone(d, id)
		if seen[id] || stone == nil || stone.Lock || stone.Box != 0 {
			return nil, Deny("rune materials missing, locked or inlaid")
		}
		seen[id] = true
		stones = append(stones, *stone)
	}
	for _, s := range stones {
		if len(s.PropList) != len(stones[0].PropList) {
			return nil, Deny("rune material property count mismatch")
		}
	}
	return stones, nil
}
func (e *Engine) runeCompound(r *storage.Role, d *RuneData, ids []int64, fuse bool) (RuneStoneInfo, error) {
	want := 3
	if fuse {
		want = 2
	}
	stones, err := e.runeSelect(d, ids, want)
	if err != nil {
		return RuneStoneInfo{}, err
	}
	props := len(stones[0].PropList)
	if fuse {
		if Get(r, 2121) < e.Config.Constants.N("RUNE_RECAST_UNLOCK_CON") {
			return RuneStoneInfo{}, Deny("rune recast not unlocked")
		}
	} else {
		rates := e.Config.Constants.A("CompoundStoneRate")
		if props < 1 || props > len(rates) {
			return RuneStoneInfo{}, Deny("rune compound property limit")
		}
		roll, err := randomBelow(1000)
		if err != nil {
			return RuneStoneInfo{}, err
		}
		success := roll < gameconfig.Number(rates[props-1])
		var stat *RuneCompoundInfo
		for i := range d.Compounds {
			if d.Compounds[i].PropCnt == int64(props) {
				stat = &d.Compounds[i]
				break
			}
		}
		if stat == nil {
			d.Compounds = append(d.Compounds, RuneCompoundInfo{PropCnt: int64(props)})
			stat = &d.Compounds[len(d.Compounds)-1]
		}
		stat.RandCnt++
		if success {
			props++
			stat.SuccessCnt++
		}
	}
	tid, err := e.runeShapeForCount(props)
	if err != nil {
		return RuneStoneInfo{}, err
	}
	runeRemove(d, ids)
	stone, err := e.runeCreate(r, d, tid)
	if err != nil {
		return RuneStoneInfo{}, err
	}
	if fuse && props == 4 {
		r.Set(3121, Get(r, 3121)+1)
	}
	return stone, nil
}
func (e *Engine) CompoundRuneStone(r *storage.Role, ids []int64, fuse bool) (RuneStoneInfo, error) {
	if err := e.runeRequire(r); err != nil {
		return RuneStoneInfo{}, err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return RuneStoneInfo{}, err
	}
	stone, err := e.runeCompound(r, &d, ids, fuse)
	if err != nil {
		return stone, err
	}
	return stone, e.runeSave(r, d)
}
func (e *Engine) runeSameColor(s RuneStoneInfo) bool {
	if len(s.PropList) <= 1 {
		return false
	}
	color := e.Config.Get("RuneStonePiece", s.PropList[0].Tid).N("soldier_type")
	for _, p := range s.PropList[1:] {
		if e.Config.Get("RuneStonePiece", p.Tid).N("soldier_type") != color {
			return false
		}
	}
	return true
}
func (e *Engine) OneKeyCompoundRune(r *storage.Role, props, count int64, failContinue, banSameColor bool) (RuneCompoundResult, error) {
	out := RuneCompoundResult{CostList: []int64{}, NewStoneList: []RuneStoneInfo{}}
	if err := e.runeRequire(r); err != nil {
		return out, err
	}
	if Get(r, Key(2004, 2050)) == 0 || props < 1 || props > int64(len(e.Config.Constants.A("CompoundStoneRate"))) || count < 1 || count > e.Config.Constants.N("RUNE_STONE_ONE_KEY_COMPOUND_LIMIT") {
		return out, Deny("rune one-key limit or module locked")
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return out, err
	}
	oldMax := d.MaxStoneID
	selected := map[int64]bool{}
	selecting := true
	candidates := func() []int64 {
		ids := []int64{}
		for _, s := range d.Stones {
			if s.Box == 0 && !s.Lock && int64(len(s.PropList)) == props && (!banSameColor || !e.runeSameColor(s)) && (selecting || selected[s.ID] || (failContinue && s.ID > oldMax)) {
				ids = append(ids, s.ID)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		return ids
	}
	initial := candidates()
	if int64(len(initial)) < count*3 {
		return out, Deny("not enough rune compound materials")
	}
	for _, id := range initial[:count*3] {
		selected[id] = true
	}
	selecting = false
	for n := int64(0); n < count || failContinue; n++ {
		ids := candidates()
		if len(ids) < 3 {
			if n < count {
				return out, Deny("rune compound candidate shortage")
			}
			break
		}
		used := append([]int64{}, ids[:3]...)
		if _, err := e.runeCompound(r, &d, used, false); err != nil {
			return out, err
		}
		out.CostList = append(out.CostList, used...)
		out.CompoundTimes++
	}
	for _, stone := range d.Stones {
		if stone.ID > oldMax {
			out.NewStoneList = append(out.NewStoneList, stone)
		}
	}
	return out, e.runeSave(r, d)
}
