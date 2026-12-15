package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarPersonalArmy struct {
	Kind, Slot, UnionID, Round, City, Start, Arrival, End, ReturnEnd, State int64
	Path                                                                    []int64
	Stats                                                                   WarSoldierStats
	Enemy                                                                   []battle.Army
	EnemyTid                                                                int64
	Settled                                                                 bool
}
type WarPersonalBattleResult struct {
	Win        bool
	Own, Enemy WarRecordTeam
}

func (e *Engine) warPersonalBattleDispatch(r *storage.Role, slot *WarPersonalSlot, args gameconfig.Row) error {
	kind := args.N("soldierType")
	state := Get(r, Key(89041, kind))
	if kind < 1 || kind > 4 || (state != 0 && state != 8) {
		return Deny("personal troops unavailable")
	}
	count := Get(r, Key(90041, kind))
	if count <= 0 {
		return Deny("no deployed personal troops")
	}
	city := args.N("cityTid")
	if city != slot.City {
		return Deny("personal target city mismatch")
	}
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err := e.warMassPath(r, city, path); err != nil {
		return err
	}
	duration := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	fightTime := e.Config.Constants.N("WAR_GRAB_FIGHT_TIME")
	if duration <= 0 || fightTime <= 0 {
		return Deny("personal battle time configuration missing")
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return err
	}
	cfg := e.Config.Get("GrabPersonalEvent", slot.Event)
	if cfg == nil || cfg.N("type") != 202 {
		return Deny("personal battle configuration missing")
	}
	npc := cfg.N("npc")
	if Get(r, 62041) != 0 {
		npc = cfg.N("mess_npc")
	}
	enemy, err := e.siegeNPCArmy(r, npc)
	if err != nil {
		return err
	}
	npcCfg := e.Config.Get("WarSoldierNpc", npc)
	if npcCfg == nil || len(npcCfg.A("soldier_tid_list")) == 0 {
		return Deny("personal enemy soldier missing")
	}
	typ := e.Config.Get("GrabEventType", 202)
	if typ == nil {
		return Deny("personal battle cost missing")
	}
	if err = Spend(r, e.Config.Constants.N("WAR_GRAB_ITEM"), typ.N("cost_count")); err != nil {
		return err
	}
	all, err := readPrivate[map[int64]*WarPersonalArmy](r, "war:personal-army")
	if err != nil {
		return err
	}
	if all == nil {
		all = map[int64]*WarPersonalArmy{}
	}
	all[kind] = &WarPersonalArmy{Kind: kind, Slot: slot.ID, UnionID: Get(r, 1052), Round: Get(r, 63041), City: city, Start: e.Sec(), Arrival: e.Sec() + duration, End: e.Sec() + duration + fightTime, ReturnEnd: e.Sec() + duration*2 + fightTime, State: 1, Path: path, Stats: stats, Enemy: enemy, EnemyTid: gameconfig.Number(npcCfg.A("soldier_tid_list")[0])}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return err
	}
	r.Set(Key(89041, kind), 1)
	slot.Start = e.Sec()
	slot.End = e.Sec() + duration + fightTime
	return writePrivate(r, "war:personal-army", all)
}
func (e *Engine) WarPersonalBattleSync(r *storage.Role) error {
	all, err := readPrivate[map[int64]*WarPersonalArmy](r, "war:personal-army")
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return nil
	}
	slots, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return err
	}
	ids := []int64{}
	for k := range all {
		ids = append(ids, k)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := all[ids[i]], all[ids[j]]
		if a.End != b.End {
			return a.End < b.End
		}
		return ids[i] < ids[j]
	})
	for _, kind := range ids {
		a := all[kind]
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
			if slot := slots.Slots[a.Slot]; slot != nil && slot.Start == a.Start {
				delete(slots.Slots, a.Slot)
			}
			delete(all, kind)
			continue
		}
		if a.State == 0 {
			continue
		}
		if e.Sec() >= a.Arrival && !a.Settled {
			a.State = 5
		}
		if e.Sec() >= a.End && !a.Settled {
			typ := e.Config.Get("SoldierType", kind)
			if typ == nil || a.Stats.Count <= 0 {
				return Deny("personal army snapshot invalid")
			}
			count := a.Stats.Count
			own := []battle.Army{{Type: kind, Count: count, Power: float64(a.Stats.Power) / float64(count), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")}}
			ownPower, enemyPower := battle.ArmyPower(own, a.Enemy, 0, 0), battle.ArmyPower(a.Enemy, own, 0, 0)
			win := ownPower >= enemyPower
			loss := (count + 9) / 10
			if win {
				loss = max(int64(1), (count+99)/100)
			}
			left := max(int64(0), count-loss)
			enemyCount := int64(0)
			for _, v := range a.Enemy {
				enemyCount += v.Count
			}
			enemyDie := int64(0)
			if win {
				enemyDie = enemyCount
			}
			r.Set(Key(90041, kind), left)
			slot := slots.Slots[a.Slot]
			if slot != nil {
				slot.Finish = true
				slot.Battle = &WarPersonalBattleResult{Win: win, Own: WarRecordTeam{Tid: a.Stats.Soldier, Power: int64(ownPower), Total: count, Die: count - left, Left: left}, Enemy: WarRecordTeam{Tid: a.EnemyTid, Power: int64(enemyPower), Total: enemyCount, Die: enemyDie, Left: enemyCount - enemyDie}}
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
	return writePrivate(r, "war:personal-army", all)
}
func WarPersonalArmySnapshot(r *storage.Role) ([]any, error) {
	all, err := readPrivate[map[int64]*WarPersonalArmy](r, "war:personal-army")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range all {
		if a.State == 0 || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) || Get(r, Key(89041, a.Kind)) != a.State {
			continue
		}
		start, target := Get(r, 21041), a.City
		begin, end := a.Start, a.Arrival
		path := append([]int64{}, a.Path...)
		if a.State == 5 {
			begin, end = a.Arrival, a.End
		}
		if a.State == 2 {
			start, target = a.City, Get(r, 21041)
			begin, end = a.End, a.ReturnEnd
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
		}
		if a.State == 0 {
			target = Get(r, 21041)
			begin, end = 0, 0
			path = []int64{}
		}
		out = append(out, map[string]any{"soldier": a.Stats.Soldier, "soldierPower": a.Stats.Power, "roleId": r.ID, "unionId": a.UnionID, "soldierType": a.Kind, "soldierCount": Get(r, Key(90041, a.Kind)), "state": a.State, "targetType": int64(202), "targetParam": a.Slot, "start": start, "target": target, "startTime": begin, "endTime": end, "pathList": path, "food": Get(r, Key(91041, a.Kind))})
	}
	return out, nil
}
