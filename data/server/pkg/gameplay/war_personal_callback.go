package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// The generic return movement owns the troops after callback. Removing the
// personal army prevents later personal settlement from overwriting them.
func (e *Engine) WarPersonalCallback(r *storage.Role, args gameconfig.Row) (any, error) {
	kind, typ := args.N("soldierType"), args.N("fightType")
	if typ == 3 || typ == 2 {
		return e.WarFieldCallback(r, kind, typ)
	}
	if kind < 1 || kind > 4 || (typ != 202 && typ != 203) {
		return nil, Deny("unsupported personal callback")
	}
	slots, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return nil, err
	}
	var m *WarMovement
	if typ == 202 {
		all, er := readPrivate[map[int64]*WarPersonalArmy](r, "war:personal-army")
		if er != nil {
			return nil, er
		}
		a := all[kind]
		if a == nil || a.State != 1 || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) || Get(r, Key(89041, kind)) != 1 {
			return nil, Deny("battle army cannot recall")
		}
		m = &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 1, Start: Get(r, 21041), Target: a.City, Begin: a.Start, End: a.Arrival, Path: append([]int64{}, a.Path...)}
		if slot := slots.Slots[a.Slot]; slot != nil {
			slot.Start = 0
			slot.End = 0
			slot.Finish = false
			slot.Battle = nil
		}
		delete(all, kind)
		if er = writePrivate(r, "war:personal-army", all); er != nil {
			return nil, er
		}
	} else {
		all, er := readPrivate[map[int64]*WarPersonalCollector](r, "war:personal-collect")
		if er != nil {
			return nil, er
		}
		a := all[kind]
		if a == nil || (a.State != 1 && a.State != 9) || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) || Get(r, Key(89041, kind)) != a.State {
			return nil, Deny("collector cannot recall")
		}
		m = &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 1, Start: Get(r, 21041), Target: a.City, Begin: a.Start, End: a.Arrival, Path: append([]int64{}, a.Path...)}
		if slot := slots.Slots[a.Slot]; slot != nil {
			if a.State == 9 {
				if a.Speed <= 0 {
					return nil, Deny("collector rate snapshot missing")
				}
				elapsed := max(int64(0), min(e.Sec(), a.End)-a.Arrival)
				slot.Collected = min(slot.Count, int64(math.Floor(float64(elapsed)*a.Speed)))
				if slot.Collected > 0 {
					slot.Notified = true
					slot.Finish = true
					slot.End = e.Sec()
				} else {
					slot.Start = 0
					slot.End = 0
				}
			} else {
				slot.Start = 0
				slot.End = 0
			}
		}
		delete(all, kind)
		if er = writePrivate(r, "war:personal-collect", all); er != nil {
			return nil, er
		}
	}
	// Event path duration includes its first city, unlike ordinary city travel.
	// Keep State1 with the original arrival so the existing interpolation helper
	// returns over the elapsed segment when recalled in transit, or the full
	// elapsed path when collection has already begun.
	e.returnWarMovement(r, m)
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	if moves == nil {
		moves = map[int64]*WarMovement{}
	}
	moves[kind] = m
	r.Set(Key(89041, kind), m.State)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	if err = writePrivate(r, "war:personal", slots); err != nil {
		return nil, err
	}
	return true, nil
}
