package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarFieldArmy struct {
	WarPersonalArmy
	Type                      int64
	RewardItems, RewardCounts []int64
	Event                     int64
	Result                    *WarPersonalBattleResult
	Award                     *Award
	Notified                  bool
}

func (e *Engine) WarFieldDispatch(r *storage.Role, args gameconfig.Row) (any, error) {
	kind := args.N("soldierType")
	state := Get(r, Key(89041, kind))
	count := Get(r, Key(90041, kind))
	if kind < 1 || kind > 4 || (state != 0 && state != 8) || count <= 0 {
		return nil, Deny("field troops unavailable")
	}
	id, city := args.N("id"), args.N("cityTid")
	row := e.Config.Get("WarCity", city)
	pos := id % 100
	if id/100 != city || row == nil || row.N("map") != Get(r, 71041) || pos < 0 || pos >= int64(len(row.A("soldier_event"))) {
		return nil, Deny("invalid public soldier position")
	}
	lv := gameconfig.Number(row.A("soldier_event")[pos])
	if lv <= 0 || lv > Get(r, 19043)+1 {
		return nil, Deny("previous soldier level required")
	}
	var cfg gameconfig.Row
	for _, v := range e.Config.Tables["GrabSoldierEvent"] {
		if v.N("lv") == lv && v.N("round") <= Get(r, 63041) && (cfg == nil || v.N("round") > cfg.N("round") || v.N("round") == cfg.N("round") && v.N("tid") < cfg.N("tid")) {
			cfg = v
		}
	}
	if cfg == nil || e.warEventOpeningTime(r, cfg.N("open_time")) > e.Sec() {
		return nil, Deny("soldier event not open")
	}
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err := e.warMassPath(r, city, path); err != nil {
		return nil, err
	}
	travel := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	fight := e.Config.Constants.N("WAR_GRAB_FIGHT_TIME")
	if travel <= 0 || fight <= 0 {
		return nil, Deny("field duration missing")
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return nil, err
	}
	npc := cfg.N("npc")
	if Get(r, 62041) > 0 {
		npc = cfg.N("mess_npc")
	}
	enemy, err := e.siegeNPCArmy(r, npc)
	if err != nil {
		return nil, err
	}
	npcCfg := e.Config.Get("WarSoldierNpc", npc)
	if npcCfg == nil || len(npcCfg.A("soldier_tid_list")) == 0 {
		return nil, Deny("field NPC missing")
	}
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil {
		return nil, err
	}
	if all == nil {
		all = map[int64]*WarFieldArmy{}
	}
	for _, a := range all {
		if a.State != 0 && a.Slot == id {
			return nil, Deny("already fighting this public event")
		}
	}
	typ := e.Config.Get("GrabEventType", 3)
	if typ == nil {
		return nil, Deny("field cost missing")
	}
	if err = Spend(r, e.Config.Constants.N("WAR_GRAB_ITEM"), typ.N("cost_count")); err != nil {
		return nil, err
	}
	all[kind] = &WarFieldArmy{WarPersonalArmy: WarPersonalArmy{Kind: kind, Slot: id, UnionID: Get(r, 1052), Round: Get(r, 63041), City: city, Start: e.Sec(), Arrival: e.Sec() + travel, End: e.Sec() + travel + fight, ReturnEnd: e.Sec() + 2*travel + fight, State: 1, Path: path, Stats: stats, Enemy: enemy, EnemyTid: gameconfig.Number(npcCfg.A("soldier_tid_list")[0])}, Event: cfg.N("tid")}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	r.Set(Key(89041, kind), 1)
	return true, writePrivate(r, "war:field-armies", all)
}

func (e *Engine) WarFieldSync(r *storage.Role) error {
	home := e.Config.Get("WarCity", Get(r, 21041))
	if home != nil && len(home.A("leader_pos")) > 0 {
		pos := gameconfig.Number(home.A("leader_pos")[0])
		if e.Config.Get("WarTilePos", pos) == nil {
			return Deny("leader tile missing")
		}
		r.Set(24043, pos)
	}
	for _, city := range e.Config.Tables["WarCity"] {
		if city.N("map") != Get(r, 71041) {
			continue
		}
		for i := range city.A("soldier_event") {
			if i >= len(city.A("soldier_event_pos")) {
				return Deny("field city position missing")
			}
			pos := gameconfig.Number(city.A("soldier_event_pos")[i])
			if e.Config.Get("WarTilePos", pos) == nil {
				return Deny("field tile missing")
			}
			r.Set(Key(25043, city.N("tid")*100+int64(i)), pos)
		}
	}
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil || len(all) == 0 {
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
			cfg := e.Config.Get("GrabSoldierEvent", a.Event)
			if a.Type == 2 {
				cfg = e.Config.Get("GrabLeaderEvent", a.Event)
			}
			if typ == nil || cfg == nil || a.Stats.Count <= 0 {
				return Deny("field snapshot invalid")
			}
			count := a.Stats.Count
			own := []battle.Army{{Type: kind, Count: count, Power: float64(a.Stats.Power) / float64(count), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")}}
			ownPower, enemyPower := battle.ArmyPower(own, a.Enemy, 0, 0), battle.ArmyPower(a.Enemy, own, 0, 0)
			win := ownPower >= enemyPower
			loss := (count + 9) / 10
			if win {
				loss = max(int64(1), (count+49)/50)
				if a.Type == 2 {
					loss = max(int64(1), (count+99)/100)
				}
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
			a.Result = &WarPersonalBattleResult{Win: win, Own: WarRecordTeam{Tid: a.Stats.Soldier, Power: int64(ownPower), Total: count, Die: loss, Left: left}, Enemy: WarRecordTeam{Tid: a.EnemyTid, Power: int64(enemyPower), Total: enemyCount, Die: enemyDie, Left: enemyCount - enemyDie}}
			a.Award = NewAward()
			if win {
				items, counts := cfg.A("base_items"), cfg.A("base_item_counts")
				first := Get(r, 19043) < cfg.N("lv")
				if first {
					items, counts = cfg.A("first_items"), cfg.A("first_item_counts")
				}
				if a.Type == 2 {
					first = true
					items, counts = cfg.A("items"), cfg.A("item_counts")
				}
				if len(items) != len(counts) || len(items) == 0 {
					return Deny("field reward config missing")
				}
				for i, item := range items {
					if a.Type == 2 {
						a.RewardItems = append(a.RewardItems, gameconfig.Number(item))
						a.RewardCounts = append(a.RewardCounts, gameconfig.Number(counts[i]))
					}
					if er := e.Grant(r, a.Award, gameconfig.Number(item), gameconfig.Number(counts[i])); er != nil {
						return er
					}
				}
				if !first && len(cfg.A("other_items")) > 0 {
					weights := cfg.A("other_item_weights")
					if len(weights) != len(cfg.A("other_items")) || len(weights) != len(cfg.A("other_item_counts")) {
						return Deny("field drop config invalid")
					}
					cursor, er := readPrivate[int64](r, "war:field-drop-cursor")
					if er != nil {
						return er
					}
					total := int64(0)
					for _, w := range weights {
						total += max(int64(0), gameconfig.Number(w))
					}
					if total <= 0 {
						return Deny("field drop weights missing")
					}
					pick := cursor % total
					for i, w := range weights {
						pick -= max(int64(0), gameconfig.Number(w))
						if pick < 0 {
							if er = e.Grant(r, a.Award, gameconfig.Number(cfg.A("other_items")[i]), gameconfig.Number(cfg.A("other_item_counts")[i])); er != nil {
								return er
							}
							break
						}
					}
					if er = writePrivate(r, "war:field-drop-cursor", cursor+1); er != nil {
						return er
					}
				}
				if a.Type == 2 {
					r.Set(18043, a.Event)
				} else {
					r.Set(19043, max(Get(r, 19043), cfg.N("lv")))
				}
			}
			r.Set(Key(90041, kind), left)
			if err := appendWarEventReceipt(r, WarEventReceipt{Event: a.Event, Type: warFieldType(a), Win: a.Result.Win, Award: a.Award}); err != nil {
				return err
			}
			a.Settled = true
			a.State = 2
		}
		if a.Settled && e.Sec() >= a.ReturnEnd {
			a.State = 0
		}
		r.Set(Key(89041, kind), a.State)
	}
	return writePrivate(r, "war:field-armies", all)
}

func WarFieldTeams(r *storage.Role) ([]any, error) {
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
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
		if a.State == 5 {
			begin, end = a.Arrival, a.End
		}
		if a.State == 2 {
			start, target, begin, end = a.City, Get(r, 21041), a.End, a.ReturnEnd
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
		}
		out = append(out, map[string]any{"roleId": r.ID, "unionId": a.UnionID, "soldierType": a.Kind, "soldier": a.Stats.Soldier, "soldierPower": a.Stats.Power, "soldierCount": Get(r, Key(90041, a.Kind)), "state": a.State, "targetType": warFieldType(a), "targetParam": a.Slot, "start": start, "target": target, "startTime": begin, "endTime": end, "pathList": path, "food": Get(r, Key(91041, a.Kind))})
	}
	return out, nil
}

type WarFieldResultPush struct {
	Account       string
	Kind, Started int64
}

func (p *WarFieldResultPush) SharedAccount() string { return p.Account }
func (p *WarFieldResultPush) Refresh(r *storage.Role) (int, any, error) {
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil {
		return 0, nil, err
	}
	a := all[p.Kind]
	if a == nil || a.Start != p.Started || a.Result == nil || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
		return 0, nil, nil
	}
	team := func(role int64, v WarRecordTeam) any {
		return map[string]any{"roleId": role, "power": v.Power, "lossInfo": map[string]any{"soldierTid": v.Tid, "total": v.Total, "injury": v.Hurt, "die": v.Die, "left": v.Left}}
	}
	winner := int64(0)
	if a.Result.Win {
		winner = r.ID
	}
	data := map[string]any{"tid": a.Event, "type": warFieldType(a), "myTeam": team(r.ID, a.Result.Own), "enemyTeam": team(0, a.Result.Enemy), "winRoleId": winner, "defenders": int64(0), "unionId": a.UnionID, "cityTid": a.City, "posTid": Get(r, Key(25043, a.Slot)), "masterId": int64(0), "award": a.Award}
	if a.Type == 2 {
		data["posTid"] = a.Slot
		return 800900562, map[string]any{"win": a.Result.Win, "newLeaderTid": a.Event, "awardItems": a.RewardItems, "awardCounts": a.RewardCounts, "fightInfo": data}, nil
	}
	return 80090108, data, nil
}
func WarFieldNotices(r *storage.Role) ([]*WarFieldResultPush, error) {
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil {
		return nil, err
	}
	out := []*WarFieldResultPush{}
	for _, a := range all {
		if a.Result != nil && !a.Notified {
			a.Notified = true
			out = append(out, &WarFieldResultPush{Account: r.Account, Kind: a.Kind, Started: a.Start})
		}
	}
	return out, writePrivate(r, "war:field-armies", all)
}

func (e *Engine) WarFieldCallback(r *storage.Role, kind int64, expected int64) (any, error) {
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil {
		return nil, err
	}
	a := all[kind]
	if a == nil || warFieldType(a) != expected || a.State != 1 || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) || Get(r, Key(89041, kind)) != 1 {
		return nil, Deny("field troops cannot recall")
	}
	m := &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 1, Start: Get(r, 21041), Target: a.City, Begin: a.Start, End: a.Arrival, Path: append([]int64{}, a.Path...)}
	e.returnWarMovement(r, m)
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	if moves == nil {
		moves = map[int64]*WarMovement{}
	}
	moves[kind] = m
	delete(all, kind)
	r.Set(Key(89041, kind), m.State)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	return true, writePrivate(r, "war:field-armies", all)
}

func warFieldType(a *WarFieldArmy) int64 {
	if a.Type == 2 {
		return 2
	}
	return 3
}
