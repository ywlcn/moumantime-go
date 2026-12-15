package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) egyptAutoSummonAllowed(r *storage.Role, id, at int64) bool {
	typeID := e.Config.Get("EgyptBuild", id).N("type")
	module := int64(2046)
	if typeID == 103 {
		module = 2051
	}
	return Get(r, Key(2004, module)) > 0 || Get(r, Key(2096, 4)) > 0 || Get(r, Key(1096, 4)) > at
}

func (e *Engine) ToggleEgyptAutoSummon(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptBuild", id)
	if row == nil || (row.N("type") != 101 && row.N("type") != 103) || Get(r, Key(20113, id)) == 0 {
		return Deny("Egypt automatic recruitment building locked")
	}
	if Get(r, Key(26113, id)) > 0 {
		r.Set(Key(26113, id), false)
		delete(r.State, fmt.Sprintf("egypt:auto:at:%d", id))
		return nil
	}
	if !e.egyptAutoSummonAllowed(r, id, e.Sec()) {
		return Deny("Egypt automatic recruitment locked")
	}
	r.Set(Key(26113, id), true)
	r.State[fmt.Sprintf("egypt:auto:at:%d", id)] = e.Sec()
	return e.EgyptSync(r)
}

// The original client has both live summon calls and summonOffline. Locally,
// Sync settles real queues and purchases subsequent batches from actual funds.
// Work is bounded to 256 cycles per building per Sync; unfinished old queues
// and cursor remain durable so later transactions continue without duplication.
func (e *Engine) egyptAutoSummonSync(r *storage.Role) error {
	if r.State["egypt:automation:busy"] > 0 {
		return nil
	}
	for _, building := range e.Config.Tables["EgyptBuild"] {
		id := building.N("tid")
		if Get(r, Key(26113, id)) == 0 {
			continue
		}
		if building.N("type") != 101 && building.N("type") != 103 {
			return Deny("invalid Egypt automatic recruitment state")
		}
		cursorKey := fmt.Sprintf("egypt:auto:at:%d", id)
		at := r.State[cursorKey]
		if at <= 0 || at > e.Sec() {
			at = e.Sec()
		}
		for step := 0; step < 256; step++ {
			for _, slot := range e.Config.Tables["EgyptBuildSummon"] {
				if slot.N("build") != id {
					continue
				}
				sid := slot.N("tid")
				count := Get(r, Key(17113, sid))
				if count == 0 || Get(r, Key(19113, sid)) > at {
					continue
				}
				r.Set(Key(38113, id), Get(r, Key(38113, id))+count)
				if building.N("type") == 101 {
					r.Set(33113, Get(r, 33113)+count)
				} else {
					kind := e.EgyptSoldierTypeForBuild(id)
					r.Set(Key(36113, kind), Get(r, Key(36113, kind))+count)
				}
				r.Set(Key(17113, sid), 0)
				r.Set(Key(18113, sid), 0)
				r.Set(Key(19113, sid), 0)
			}
			if e.egyptAutoSummonAllowed(r, id, at) {
				props, err := e.EgyptProps(r, id)
				if err != nil {
					return err
				}
				limit := e.Config.Constants.N("EGYPT_SUMMON_COUNT") + int64(props[410])
				capacity := int64(props[419])
				if building.N("type") == 103 {
					p, err := e.EgyptSoldierProps(r, e.EgyptSoldierTypeForBuild(id))
					if err != nil {
						return err
					}
					capacity = int64(p[408])
				}
				for range e.Config.Tables["EgyptBuildSummon"] {
					count := min(limit, capacity-Get(r, Key(38113, id))-e.egyptSummonPending(r, id))
					if count <= 0 {
						break
					}
					attempt := egyptAutoClone(r)
					err := e.egyptSummonAt(attempt, []EgyptSummonEntry{{Build: id, Count: count}}, at)
					if err != nil {
						if !IsRefusal(err) {
							return err
						}
						break
					}
					*r = *attempt
				}
			}
			var next int64
			for _, slot := range e.Config.Tables["EgyptBuildSummon"] {
				sid := slot.N("tid")
				if slot.N("build") == id && Get(r, Key(17113, sid)) > 0 {
					end := Get(r, Key(19113, sid))
					if end > at && (next == 0 || end < next) {
						next = end
					}
				}
			}
			if next == 0 || next > e.Sec() {
				at = e.Sec()
				break
			}
			at = next
		}
		r.State[cursorKey] = at
		// A bounded pass may still contain pre-expiry history. Keep its cursor
		// eligible for continuation until that history has reached the clock.
		if at >= e.Sec() && !e.egyptAutoSummonAllowed(r, id, e.Sec()) {
			r.Set(Key(26113, id), false)
		}
	}
	return nil
}
