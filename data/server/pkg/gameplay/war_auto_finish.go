package gameplay

import (
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarAutoFinishResult struct {
	EventCount    int64  `json:"eventCount" msgpack:"eventCount"`
	ItemLack      bool   `json:"itemLack" msgpack:"itemLack"`
	CostItemCount int64  `json:"costItemCount" msgpack:"costItemCount"`
	AwardData     *Award `json:"awardData" msgpack:"awardData"`
}
type WarAutoEvent struct {
	Time, Slot, Event, Type, OwnPower, EnemyPower, Count, Loss, Resource, Amount int64
	Win                                                                          bool
}

func (e *Engine) WarAutoFinish(shared, r *storage.Role) (*WarAutoFinishResult, error) {
	if Get(r, Key(2004, 5006)) == 0 || Get(r, Key(2004, 2013)) == 0 || Get(r, 16042) != 12 || Get(r, 25041) == 0 || Get(r, 63041) == 0 {
		return nil, Deny("war assistant prerequisites unavailable")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	if err = e.WarUnionQualification(u.ForRole(r.ID)); err != nil {
		return nil, err
	}
	if Get(r, 48041) > e.Sec() {
		return nil, Deny("war rejoin cooldown")
	}
	fun := e.Config.Get("ButlerFun", 19)
	if fun == nil || fun.N("belong") != 12 || Get(r, Key(3161, 19)) == 0 {
		return nil, Deny("war assistant function disabled")
	}
	if err = e.Require(r, fun["unlock_con"], 0); err != nil {
		return nil, err
	}
	if err = e.Require(r, e.Config.Get("ButlerType", 12)["unlock_con"], 0); err != nil {
		return nil, err
	}
	trial := Get(r, Key(6161, e.Config.Constants.N("ASSISTANT_VERSION")))
	if !(Get(r, 1025) >= e.Sec() && Get(r, 1025) > 0 || trial > 0 && trial+e.Config.Constants.N("ASSISTANT_TRY_TIME") > e.Sec()) {
		return nil, Deny("actual assistant trial or card required")
	}
	last := Get(r, Key(23161, 19))
	if last > 0 && (last+28800)/86400 == (e.Sec()+28800)/86400 {
		return nil, Deny("war assistant already ran today")
	}
	if err = e.WarPersonalSync(r, false); err != nil {
		return nil, err
	}
	slots, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return nil, err
	}
	out := &WarAutoFinishResult{AwardData: NewAward()}
	ids := []int64{}
	for id := range slots.Slots {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) > 20 {
		return nil, Deny("invalid personal slot count")
	}
	ready := []any{}
	audit, err := readPrivate[[]WarAutoEvent](r, "war:auto-events:v1")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		v := slots.Slots[id]
		if v.Finish {
			ready = append(ready, id)
			continue
		}
		if v.Start != 0 {
			continue
		}
		cfg := e.Config.Get("GrabPersonalEvent", v.Event)
		typ := cfg.N("type")
		if typ != 201 && typ != 202 && typ != 203 {
			return nil, Deny("unknown actual personal event")
		}
		if v.City != Get(r, 21041) {
			continue
		}
		var stats WarSoldierStats
		kind := int64(0)
		if typ != 201 {
			for k := int64(1); k <= 4; k++ {
				status := Get(r, Key(89041, k))
				if status != 0 && status != 8 {
					continue
				}
				n := Get(r, Key(90041, k))
				if n <= 0 || n > Get(r, Key(37041, k)) {
					continue
				}
				s, er := e.WarSoldierProjection(r, k, n)
				if er != nil {
					return nil, er
				}
				if kind == 0 || s.Power > stats.Power {
					kind, stats = k, s
				}
			}
			if kind == 0 {
				continue
			}
		}
		cost := e.Config.Get("GrabEventType", typ).N("cost_count")
		energy := e.Config.Constants.N("WAR_GRAB_ITEM")
		lack := max(int64(0), cost-Get(r, Key(13005, energy)))
		if lack > 0 {
			item := e.Config.Get("Item", 110171)
			p := item.A("effect_param")
			if item.N("effect") != 8 || len(p) != 2 || gameconfig.Number(p[0]) != energy || gameconfig.Number(p[1]) <= 0 {
				return nil, Deny("war energy item config missing")
			}
			n := (lack + gameconfig.Number(p[1]) - 1) / gameconfig.Number(p[1])
			if n > Get(r, Key(13005, 110171)) || n > 1000 {
				out.ItemLack = true
				continue
			}
			if _, err = e.UseItem(r, 110171, n, nil, nil); err != nil {
				return nil, err
			}
			out.CostItemCount += n
		}
		if err = Spend(r, energy, cost); err != nil {
			return nil, err
		}
		event := WarAutoEvent{Time: e.Sec(), Slot: id, Event: v.Event, Type: typ, Win: true, Count: stats.Count, OwnPower: stats.Power}
		switch typ {
		case 202:
			npc := cfg.N("npc")
			if Get(r, 62041) != 0 {
				npc = cfg.N("mess_npc")
			}
			enemy, er := e.siegeNPCArmy(r, npc)
			if er != nil {
				return nil, er
			}
			t := e.Config.Get("SoldierType", kind)
			own := []battle.Army{{Type: kind, Count: stats.Count, Power: float64(stats.Power) / float64(stats.Count), Restricts: t.N("restrict_type"), RestrictRate: t.N("restrict_rate")}}
			ownPower, enemyPower := battle.ArmyPower(own, enemy, 0, 0), battle.ArmyPower(enemy, own, 0, 0)
			win := ownPower >= enemyPower
			loss := max(int64(1), (stats.Count+9)/10)
			if win {
				loss = max(int64(1), (stats.Count+99)/100)
			}
			enemyCount := int64(0)
			for _, x := range enemy {
				enemyCount += x.Count
			}
			enemyDie := int64(0)
			if win {
				enemyDie = enemyCount
			}
			npcCfg := e.Config.Get("WarSoldierNpc", npc)
			if len(npcCfg.A("soldier_tid_list")) == 0 {
				return nil, Deny("personal enemy soldier missing")
			}
			r.Set(Key(90041, kind), stats.Count-loss)
			v.Battle = &WarPersonalBattleResult{Win: win, Own: WarRecordTeam{Tid: stats.Soldier, Power: int64(ownPower), Total: stats.Count, Die: loss, Left: stats.Count - loss}, Enemy: WarRecordTeam{Tid: gameconfig.Number(npcCfg.A("soldier_tid_list")[0]), Power: int64(enemyPower), Total: enemyCount, Die: enemyDie, Left: enemyCount - enemyDie}}
			event.Win = win
			event.Loss = loss
			event.OwnPower = int64(ownPower)
			event.EnemyPower = int64(enemyPower)
		case 203:
			index := -1
			for i, item := range cfg.A("res") {
				if gameconfig.Number(item) == v.Resource {
					index = i
				}
			}
			if index < 0 || index >= len(cfg.A("res_rate")) || v.Count <= 0 {
				return nil, Deny("personal collect config missing")
			}
			lv := e.Config.Get("GrabLv", max(int64(1), Get(r, 22043)))
			soldier := e.Config.Get("Soldier", stats.Soldier)
			speed := float64(gameconfig.Number(cfg.A("res_rate")[index])) * (1 + float64(lv.N("collect_ratio"))/1000) * float64(stats.Count)
			duration := min(int64(math.Ceil(float64(v.Count)/speed)), soldier.N("collect_time_max"))
			if speed <= 0 || duration <= 0 {
				return nil, Deny("actual collector cannot collect")
			}
			v.Collected = min(v.Count, int64(math.Floor(speed*float64(duration))))
			event.Resource, event.Amount = v.Resource, v.Collected
		}
		// The assistant performs its own immediate visit/battle/collection action.
		// Existing in-flight events are left to their actual elapsed-time producer.
		v.Finish = true
		ready = append(ready, id)
		audit = append(audit, event)
	}
	if len(ready) == 0 {
		return out, nil
	}
	if err = writePrivate(r, "war:personal", slots); err != nil {
		return nil, err
	}
	settled, err := e.WarPersonalCommand(r, "personal-settle", gameconfig.Row{"posTidList": ready})
	if err != nil {
		return nil, err
	}
	events := settled.(map[string]any)["eventList"].([]any)
	for _, raw := range events {
		award := raw.(map[string]any)["award"].(*Award)
		out.AwardData.IDs = append(out.AwardData.IDs, award.IDs...)
		out.AwardData.Counts = append(out.AwardData.Counts, award.Counts...)
	}
	out.EventCount = int64(len(events))
	r.Set(Key(23161, 19), e.Sec())
	if len(audit) > 100 {
		audit = audit[len(audit)-100:]
	}
	return out, writePrivate(r, "war:auto-events:v1", audit)
}
