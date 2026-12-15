package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type WarPersonalCollector struct {
	Soldier, Power                                                                            int64
	Speed                                                                                     float64
	Kind, Slot, UnionID, Round, City, Start, Arrival, End, ReturnEnd, State, Resource, Amount int64
	Path                                                                                      []int64
	Settled                                                                                   bool
}

func (e *Engine) warPersonalCollectDispatch(r *storage.Role, slot *WarPersonalSlot, args gameconfig.Row) error {
	kind := args.N("soldierType")
	state := Get(r, Key(89041, kind))
	count := Get(r, Key(90041, kind))
	if kind < 1 || kind > 4 || (state != 0 && state != 8) || count <= 0 {
		return Deny("collect troops unavailable")
	}
	if args.N("cityTid") != slot.City {
		return Deny("collect city mismatch")
	}
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err := e.warMassPath(r, slot.City, path); err != nil {
		return err
	}
	cfg := e.Config.Get("GrabPersonalEvent", slot.Event)
	soldier := e.Config.Get("Soldier", Get(r, Key(2021, kind)))
	lv := e.Config.Get("GrabLv", max(int64(1), Get(r, 22043)))
	if cfg == nil || cfg.N("type") != 203 || soldier == nil || lv == nil || soldier.N("type") != kind {
		return Deny("collect config missing")
	}
	index := -1
	for i, v := range cfg.A("res") {
		if gameconfig.Number(v) == slot.Resource {
			index = i
		}
	}
	if index < 0 || index >= len(cfg.A("res_rate")) {
		return Deny("collect resource missing")
	}
	speed := float64(gameconfig.Number(cfg.A("res_rate")[index])) * (1 + float64(lv.N("collect_ratio"))/1000) * float64(count)
	if speed <= 0 || slot.Count <= 0 {
		return Deny("invalid collect speed")
	}
	duration := min(int64(math.Ceil(float64(slot.Count)/speed)), soldier.N("collect_time_max"))
	travel := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	if duration <= 0 || travel <= 0 {
		return Deny("invalid collect time")
	}
	amount := min(slot.Count, int64(math.Floor(speed*float64(duration))))
	all, err := readPrivate[map[int64]*WarPersonalCollector](r, "war:personal-collect")
	if err != nil {
		return err
	}
	if all == nil {
		all = map[int64]*WarPersonalCollector{}
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return err
	}
	all[kind] = &WarPersonalCollector{Soldier: stats.Soldier, Power: stats.Power, Speed: speed, Kind: kind, Slot: slot.ID, UnionID: Get(r, 1052), Round: Get(r, 63041), City: slot.City, Start: e.Sec(), Arrival: e.Sec() + travel, End: e.Sec() + travel + duration, ReturnEnd: e.Sec() + travel*2 + duration, State: 1, Resource: slot.Resource, Amount: amount, Path: path}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return err
	}
	slot.CollectRate = 0
	slot.Start = e.Sec() + travel
	slot.End = e.Sec() + travel + duration
	r.Set(Key(89041, kind), 1)
	return writePrivate(r, "war:personal-collect", all)
}

func (e *Engine) WarPersonalCollectSync(r *storage.Role) error {
	all, err := readPrivate[map[int64]*WarPersonalCollector](r, "war:personal-collect")
	if err != nil || len(all) == 0 {
		return err
	}
	slots, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return err
	}
	for kind, a := range all {
		if a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
			if Get(r, Key(89041, kind)) == a.State && a.State != 0 {
				moves, er := readPrivate[map[int64]*WarMovement](r, "war:movement")
				if er != nil {
					return er
				}
				if moves[kind] == nil {
					r.Set(Key(89041, kind), 0)
				}
			}
			if slot := slots.Slots[a.Slot]; slot != nil && slot.Start == a.Arrival {
				delete(slots.Slots, a.Slot)
			}
			delete(all, kind)
			continue
		}
		if a.State == 0 {
			continue
		}
		if a.Soldier == 0 {
			stats, er := e.WarSoldierProjection(r, kind, Get(r, Key(90041, kind)))
			if er != nil {
				return er
			}
			a.Soldier, a.Power = stats.Soldier, stats.Power
		}
		if e.Sec() >= a.Arrival && !a.Settled {
			a.State = 9
			if slot := slots.Slots[a.Slot]; slot != nil {
				slot.CollectRate = a.Speed
				if slot.CollectRate == 0 && a.End > a.Arrival {
					slot.CollectRate = float64(a.Amount) / float64(a.End-a.Arrival)
				}
			}
		}
		if e.Sec() >= a.End && !a.Settled {
			if slot := slots.Slots[a.Slot]; slot != nil {
				slot.Finish = true
				slot.Collected = a.Amount
			}
			a.Settled = true
			a.State = 2
		}
		if a.Settled && e.Sec() >= a.ReturnEnd {
			a.State = 0
		}
		r.Set(Key(89041, kind), a.State)
	}
	if err = writePrivate(r, "war:personal", slots); err != nil {
		return err
	}
	return writePrivate(r, "war:personal-collect", all)
}

func WarPersonalCollectSnapshot(r *storage.Role) ([]any, error) {
	all, err := readPrivate[map[int64]*WarPersonalCollector](r, "war:personal-collect")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range all {
		if a.State == 0 || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) || Get(r, Key(89041, a.Kind)) != a.State {
			continue
		}
		start, target, begin, end := Get(r, 21041), a.City, a.Start, a.Arrival
		path := append([]int64{}, a.Path...)
		if a.State == 9 {
			begin, end = a.Arrival, a.End
		}
		if a.State == 2 {
			start, target, begin, end = a.City, Get(r, 21041), a.End, a.ReturnEnd
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
		}
		out = append(out, map[string]any{"soldier": a.Soldier, "soldierPower": a.Power, "roleId": r.ID, "unionId": a.UnionID, "soldierType": a.Kind, "soldierCount": Get(r, Key(90041, a.Kind)), "state": a.State, "targetType": int64(203), "targetParam": a.Slot, "start": start, "target": target, "startTime": begin, "endTime": end, "pathList": path, "food": Get(r, Key(91041, a.Kind))})
	}
	return out, nil
}
