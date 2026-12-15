package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const PloyKey = "ploy:inventory"

type PloyLevelCount struct {
	Level int64 `json:"level" msgpack:"level"`
	Count int64 `json:"count" msgpack:"count"`
}
type PloyInfo struct {
	Tid          int64            `json:"tid" msgpack:"tid"`
	LevelCntData []PloyLevelCount `json:"levelCntData" msgpack:"levelCntData"`
}
type ployInventory map[int64]map[int64]int64

func ployRead(r *storage.Role) (ployInventory, error) {
	p, err := readPrivate[ployInventory](r, PloyKey)
	if p == nil {
		p = ployInventory{}
	}
	return p, err
}
func (e *Engine) PloySnapshot(r *storage.Role) ([]PloyInfo, error) {
	p, err := ployRead(r)
	if err != nil {
		return nil, err
	}
	out := []PloyInfo{}
	for id, levels := range p {
		row := PloyInfo{Tid: id, LevelCntData: []PloyLevelCount{}}
		for lv, n := range levels {
			if n > 0 {
				row.LevelCntData = append(row.LevelCntData, PloyLevelCount{Level: lv, Count: n})
			}
		}
		sort.Slice(row.LevelCntData, func(i, j int) bool { return row.LevelCntData[i].Level < row.LevelCntData[j].Level })
		if len(row.LevelCntData) > 0 {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tid < out[j].Tid })
	return out, nil
}
func (e *Engine) ployNormal(id int64) bool {
	return e.Config.Get("Ploy", id) != nil && e.Config.Get("Item", id).N("quality") >= 2 && e.Config.Get("Item", id).N("quality") <= 5
}
func (e *Engine) ployProject(r *storage.Role, p ployInventory) {
	for id, levels := range p {
		highest := int64(0)
		for lv, n := range levels {
			if n > 0 {
				highest = max(highest, lv)
			}
		}
		r.Set(Key(16122, id), highest)
		if highest > 0 {
			r.Set(Key(9122, id), true)
		}
		slot := e.Config.Get("Ploy", id).N("childType")
		if Get(r, Key(3122, slot)) == id && highest > 0 {
			r.Set(Key(2122, slot), highest)
		}
	}
}
func (e *Engine) GrantPloy(r *storage.Role, a *Award, id, count int64) error {
	if !e.ployNormal(id) || count < 0 || count > 100000 {
		return Deny("unsupported strategy reward")
	}
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	if p[id] == nil {
		p[id] = map[int64]int64{}
	}
	if p[id][1] > 9007199254740991-count {
		return Deny("strategy count overflow")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	p[id][1] += count
	if Get(r, Key(16122, id)) >= e.Config.Constants.N("PLOY_DEDUCE_BEGIN_LV") {
		if err := e.ployCollapse(p[id]); err != nil {
			return err
		}
	}
	e.ployProject(r, p)
	if count > 0 {
		a.IDs = append(a.IDs, Key(13005, id))
		a.Counts = append(a.Counts, count)
	}
	return writePrivate(r, PloyKey, p)
}

// Once level 6 is unlocked the original client retains one highest strategy
// and converts every other copy into equivalent level-1 deduction materials.
func (e *Engine) ployCollapse(levels map[int64]int64) error {
	threshold := e.Config.Constants.N("PLOY_DEDUCE_BEGIN_LV")
	highest := int64(0)
	for lv, n := range levels {
		if n > 0 {
			highest = max(highest, lv)
		}
	}
	if highest < threshold {
		return nil
	}
	units := int64(0)
	for lv, n := range levels {
		if lv < 1 || lv > 50 || n < 0 {
			return Deny("invalid strategy inventory")
		}
		remaining := n
		if lv == highest {
			remaining--
		}
		factor := int64(1) << (lv - 1)
		if remaining > 0 {
			if remaining > 9007199254740991/factor || units > 9007199254740991-remaining*factor {
				return Deny("strategy conversion overflow")
			}
			units += remaining * factor
		}
		delete(levels, lv)
	}
	levels[highest] = 1
	if units > 0 {
		levels[1] = units
	}
	return nil
}
func (e *Engine) PloyCombine(r *storage.Role, id, level int64, all bool) error {
	if Get(r, Key(2004, 5005)) == 0 {
		return Deny("strategies locked")
	}
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	threshold := e.Config.Constants.N("PLOY_DEDUCE_BEGIN_LV")
	consume := e.Config.Constants.N("PLOY_LEVEL_UP_CONSUM_CNT")
	if consume != 2 || threshold < 2 || threshold > 30 {
		return Deny("invalid strategy combine configuration")
	}
	if !all && (!e.ployNormal(id) || level < 1 || level >= threshold || Get(r, Key(16122, id)) >= threshold || p[id][level] < consume) {
		return Deny("strategy combine unavailable")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	upgrades := int64(0)
	ids := []int64{id}
	if all {
		ids = []int64{}
		for id := range p {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	for _, id := range ids {
		if !e.ployNormal(id) {
			continue
		}
		levels := p[id]
		if Get(r, Key(16122, id)) >= threshold {
			if err := e.ployCollapse(levels); err != nil {
				return err
			}
			continue
		}
		if !all {
			levels[level] -= consume
			levels[level+1]++
			upgrades++
		} else {
			// One round from the pre-request counts, exactly as getBatchCombineResult.
			adds := map[int64]int64{}
			for lv, n := range levels {
				if lv < 1 || lv >= threshold {
					continue
				}
				nUp := n / consume
				if nUp > 0 {
					levels[lv] = n % consume
					adds[lv+1] += nUp
					upgrades += nUp
				}
			}
			for lv, n := range adds {
				levels[lv] += n
			}
		}
		if err := e.ployCollapse(levels); err != nil {
			return err
		}
	}
	if upgrades == 0 {
		return Deny("no combinable strategies")
	}
	if Get(r, 11122) < 0 || Get(r, 11122) > 9007199254740991-upgrades {
		return Deny("strategy combine counter overflow")
	}
	r.Set(11122, Get(r, 11122)+upgrades)
	e.ployProject(r, p)
	return writePrivate(r, PloyKey, p)
}
func (e *Engine) PloyEquip(r *storage.Role, id, level int64) error {
	row := e.Config.Get("Ploy", id)
	if row == nil {
		return Deny("unknown strategy")
	}
	slot := row.N("childType")
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	if Get(r, Key(2004, 5005)) == 0 || slot < 1 || slot > 6 || level < 1 {
		return Deny("strategy not owned at requested level")
	}
	switch {
	case e.ployNormal(id):
		if p[id][level] < 1 {
			return Deny("strategy not owned at requested level")
		}
	case e.ployMythType(id) != 0:
		// Client PloyChange lists myth strategies by max level; confirm calls equipPloy.
		if !e.ployMythUnlocked(r, id) || Get(r, Key(16122, id)) < level || p[id][level] < 1 {
			return Deny("mythic strategy not owned at requested level")
		}
	default:
		return Deny("strategy not owned at requested level")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(3122, slot), id)
	r.Set(Key(2122, slot), level)
	r.Set(Key(10122, slot), e.Sec())
	if Get(r, Key(14122, slot)) == 0 {
		r.Set(Key(14122, slot), 1)
	}
	return nil
}
func (e *Engine) PloySlotLevelUp(r *storage.Role, slot int64) error {
	row := e.Config.Get("PloySmallType", slot)
	lv := Get(r, Key(14122, slot))
	if Get(r, Key(2004, 5005)) == 0 || row == nil || Get(r, Key(3122, slot)) == 0 || lv < 0 || lv >= e.Config.Constants.N("PLOY_STUDY_MAX_LEVEL") {
		return Deny("strategy study unavailable")
	}
	ids, curves := e.Config.Constants.A("PLOY_SLOT_LEVEL_UP_COST_ID"), e.Config.Constants.A("PLOY_SLOT_LEVEL_UP_COST_LV_TID")
	if len(ids) == 0 || len(ids) != len(curves) {
		return Deny("invalid strategy study cost")
	}
	costs := map[int64]int64{}
	for i, raw := range ids {
		n, err := e.CurveValue(gameconfig.Number(curves[i]), max(1, lv))
		if err != nil {
			return err
		}
		if n < 0 {
			return Deny("invalid strategy study cost")
		}
		costs[gameconfig.Number(raw)] += n
	}
	for id, n := range costs {
		if Get(r, Key(13005, id)) < n {
			return Deny("insufficient strategy study materials")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	for id, n := range costs {
		if err := Spend(r, id, n); err != nil {
			return err
		}
	}
	r.Set(Key(14122, slot), lv+1)
	return nil
}
