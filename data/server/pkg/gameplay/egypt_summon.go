package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type EgyptSummonEntry struct{ Build, Count int64 }

func (e *Engine) egyptSummonPending(r *storage.Role, build int64) int64 {
	var count int64
	for _, slot := range e.Config.Tables["EgyptBuildSummon"] {
		if slot.N("build") == build {
			count += Get(r, Key(17113, slot.N("tid")))
		}
	}
	return count
}

func (e *Engine) SummonEgypt(r *storage.Role, entries []EgyptSummonEntry) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	return e.egyptSummonAt(r, entries, e.Sec())
}

func (e *Engine) egyptSummonAt(r *storage.Role, entries []EgyptSummonEntry, at int64) error {
	if len(entries) < 1 || len(entries) > 10 {
		return Deny("invalid Egypt summon batch")
	}
	seen := map[int64]bool{}
	for _, entry := range entries {
		id, count := entry.Build, entry.Count
		b := e.Config.Get("EgyptBuild", id)
		if b == nil || Get(r, Key(20113, id)) == 0 || (b.N("type") != 101 && b.N("type") != 103) || count <= 0 || count > 10000 || seen[id] {
			return Deny("invalid Egypt summon")
		}
		seen[id] = true
		stats, err := e.EgyptProps(r, id)
		if err != nil {
			return err
		}
		limit := e.Config.Constants.N("EGYPT_SUMMON_COUNT") + int64(stats[410])
		capacity := int64(stats[419])
		if b.N("type") == 103 {
			kind := e.EgyptSoldierTypeForBuild(id)
			soldierStats, err := e.EgyptSoldierProps(r, kind)
			if err != nil {
				return err
			}
			if Get(r, Key(24113, kind)) == 0 {
				return Deny("Egypt soldier not unlocked")
			}
			capacity = int64(soldierStats[408])
		}
		pending := e.egyptSummonPending(r, id)
		current := Get(r, Key(38113, id))
		if count > limit || current+pending+count > capacity {
			return Deny("Egypt summon capacity exceeded")
		}
		var slotID int64
		for _, slot := range e.Config.Tables["EgyptBuildSummon"] {
			if slot.N("build") == id && Get(r, Key(17113, slot.N("tid"))) == 0 {
				slotID = slot.N("tid")
				break
			}
		}
		if slotID == 0 {
			return Deny("Egypt summon queue full")
		}
		if b.N("type") == 103 {
			kind := e.EgyptSoldierTypeForBuild(id)
			unit := e.Config.Get("EgyptSoldier", Get(r, Key(24113, kind)))
			if err = e.egyptSpendArrays(r, unit.A("cost_items"), unit.A("cost_counts"), count); err != nil {
				return err
			}
		} else {
			var cost int64
			for n := int64(0); n < count; n++ {
				v, err := e.CurveValue(e.Config.Constants.N("EGYPT_SUMMON_COST"), current+pending+n+1)
				if err != nil {
					return err
				}
				if v < 0 || cost > 9000000000000000-v {
					return Deny("Egypt summon cost overflow")
				}
				cost += v
			}
			if err = Spend(r, e.Config.Constants.N("EGYPT_SUMMON_COST_ITEM"), cost); err != nil {
				return err
			}
		}
		duration := max(1, e.Config.Constants.N("EGYPT_SUMMON_DURATION")-int64(stats[401]))
		r.Set(Key(17113, slotID), count)
		r.Set(Key(18113, slotID), at)
		r.Set(Key(19113, slotID), at+duration)
	}
	return nil
}

func (e *Engine) SettleEgyptSummons(r *storage.Role, builds []int64, offline bool) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	wanted := map[int64]bool{}
	if !offline {
		if len(builds) < 1 || len(builds) > 100 {
			return Deny("invalid Egypt settlement list")
		}
		for _, id := range builds {
			kind := e.Config.Get("EgyptBuild", id).N("type")
			if kind != 101 && kind != 103 {
				return Deny("unsupported Egypt summon building")
			}
			wanted[id] = true
		}
	}
	for _, slot := range e.Config.Tables["EgyptBuildSummon"] {
		id, build := slot.N("tid"), slot.N("build")
		if !offline && !wanted[build] {
			continue
		}
		count := Get(r, Key(17113, id))
		if count == 0 || Get(r, Key(19113, id)) > e.Sec() {
			continue
		}
		r.Set(Key(38113, build), Get(r, Key(38113, build))+count)
		switch e.Config.Get("EgyptBuild", build).N("type") {
		case 101:
			r.Set(33113, Get(r, 33113)+count)
		case 103:
			kind := e.EgyptSoldierTypeForBuild(build)
			r.Set(Key(36113, kind), Get(r, Key(36113, kind))+count)
		default:
			return Deny("unsupported pending Egypt summon")
		}
		r.Set(Key(17113, id), 0)
		r.Set(Key(18113, id), 0)
		r.Set(Key(19113, id), 0)
	}
	return e.EgyptSync(r)
}

func egyptIntList(values []any) []int64 {
	out := make([]int64, len(values))
	for i, v := range values {
		out[i] = gameconfig.Number(v)
	}
	return out
}
