package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type WarRobberResult struct {
	Robber  int64  `json:"robberTid" msgpack:"robberTid"`
	Soldier int64  `json:"soldierTid" msgpack:"soldierTid"`
	Win     bool   `json:"win" msgpack:"win"`
	Award   *Award `json:"award" msgpack:"award"`
}
type warRobberArmy struct {
	WarPersonalArmy
	Robber      int64
	Battle      *WarPersonalBattleResult
	Notified    bool
	RecordSaved bool
	Pos         int64
}
type warRobberState struct {
	Armies  map[int64]*warRobberArmy
	Results []WarRobberResult
	Won     map[int64]bool
}

func (e *Engine) warRobberWonLevel(state warRobberState) int64 {
	level := int64(0)
	for id, won := range state.Won {
		if won {
			level = max(level, e.Config.Get("WarRobber", id).N("lv"))
		}
	}
	return level
}

func (e *Engine) WarRobberSync(r *storage.Role) error {
	state, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil || len(state.Armies) == 0 {
		return err
	}
	if state.Won == nil {
		state.Won = map[int64]bool{}
	}
	for kind, a := range state.Armies {
		if a == nil {
			return Deny("invalid robber army")
		}
		if err = e.warRecordRobber(r, a); err != nil {
			return err
		}
		if a.State == 0 {
			continue
		}
		if a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
			if Get(r, Key(89041, kind)) == a.State {
				r.Set(Key(89041, kind), 0)
			}
			delete(state.Armies, kind)
			continue
		}
		if !a.Settled && e.Sec() >= a.Arrival {
			a.State = 5
		}
		if !a.Settled && e.Sec() >= a.End {
			cfg := e.Config.Get("WarRobber", a.Robber)
			typ := e.Config.Get("SoldierType", kind)
			if cfg == nil || typ == nil || a.Stats.Count <= 0 {
				return Deny("invalid durable robber battle")
			}
			count := a.Stats.Count
			own := []battle.Army{{Type: kind, Count: count, Power: float64(a.Stats.Power) / float64(count), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")}}
			win := battle.ArmyPower(own, a.Enemy, 0, 0) >= battle.ArmyPower(a.Enemy, own, 0, 0)
			loss := (count + 9) / 10
			if win {
				loss = max(int64(1), (count+99)/100)
			}
			r.Set(Key(90041, kind), max(int64(0), count-loss))
			award := NewAward()
			if win {
				items, counts := cfg.A("reward_item"), cfg.A("reward_count")
				if e.warRobberWonLevel(state) >= cfg.N("lv") {
					items, counts = cfg.A("sweep_reward_item"), cfg.A("sweep_reward_count")
				}
				if len(items) == 0 || len(items) != len(counts) {
					return Deny("invalid robber reward")
				}
				for i, id := range items {
					if err = e.Grant(r, award, gameconfig.Number(id), gameconfig.Number(counts[i])); err != nil {
						return err
					}
				}
				state.Won[a.Robber] = true
				r.Set(57041, max(Get(r, 57041), cfg.N("lv")))
			}
			enemyCount := int64(0)
			for _, v := range a.Enemy {
				enemyCount += v.Count
			}
			enemyDie := int64(0)
			if win {
				enemyDie = enemyCount
			}
			a.Battle = &WarPersonalBattleResult{Win: win, Own: WarRecordTeam{Tid: a.Stats.Soldier, Power: int64(battle.ArmyPower(own, a.Enemy, 0, 0)), Total: count, Die: loss, Left: max(int64(0), count-loss)}, Enemy: WarRecordTeam{Tid: a.EnemyTid, Power: int64(battle.ArmyPower(a.Enemy, own, 0, 0)), Total: enemyCount, Die: enemyDie, Left: enemyCount - enemyDie}}
			state.Results = append(state.Results, WarRobberResult{a.Robber, a.Stats.Soldier, win, award})
			a.Settled = true
			a.State = 2
		}
		if err = e.warRecordRobber(r, a); err != nil {
			return err
		}
		if a.Settled && e.Sec() >= a.ReturnEnd {
			a.State = 0
		}
		r.Set(Key(89041, kind), a.State)
	}
	return writePrivate(r, "war:robber:v1", state)
}
func WarRobberTeams(r *storage.Role) ([]any, error) {
	state, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for kind, a := range state.Armies {
		if a.State == 0 || Get(r, Key(89041, kind)) != a.State || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
			continue
		}
		start, target := a.Path[0], a.City
		begin, end := a.Start, a.Arrival
		path := append([]int64{}, a.Path...)
		if a.State == 5 {
			begin, end = a.Arrival, a.End
		}
		if a.State == 2 {
			start, target = target, start
			begin, end = a.End, a.ReturnEnd
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
		}
		out = append(out, map[string]any{"roleId": r.ID, "unionId": a.UnionID, "soldierType": kind, "soldierCount": Get(r, Key(90041, kind)), "state": a.State, "soldier": a.Stats.Soldier, "soldierPower": a.Stats.Power, "targetType": int64(103), "targetParam": a.Robber, "start": start, "target": target, "startTime": begin, "endTime": end, "pathList": path, "food": Get(r, Key(91041, kind))})
	}
	return out, nil
}
func (e *Engine) warRobberCost(r *storage.Role, count int64) error {
	if count <= 0 || count > e.Config.Constants.N("WAR_ROBBER_BATCH") {
		return Deny("invalid robber batch")
	}
	day := (e.Sec() + 28800) / 86400
	if (Get(r, 53041)+28800)/86400 != day {
		r.Set(54041, 0)
		r.Set(55041, 0)
	}
	free := max(int64(0), e.Config.Constants.N("WAR_ROBBER_FREE_COUNT")-Get(r, 54041))
	paid := Get(r, 55041)
	cost := int64(0)
	prices := e.Config.Constants.A("WAR_ROBBER_FIGHT_COST_LIST")
	if len(prices) == 0 {
		return Deny("robber cost missing")
	}
	for n := int64(0); n < count; n++ {
		if free > 0 {
			free--
		} else {
			price := gameconfig.Number(prices[min(paid, int64(len(prices)-1))])
			if price <= 0 || cost > 9007199254740991-price {
				return Deny("invalid robber price")
			}
			cost += price
			paid++
		}
	}
	if err := Spend(r, e.Config.Constants.N("WAR_ROBBER_FIGHT_COST_ITEM"), cost); err != nil {
		return err
	}
	r.Set(53041, e.Sec())
	r.Set(54041, Get(r, 54041)+count)
	r.Set(55041, paid)
	return nil
}
func (e *Engine) WarRobber(shared, r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || Get(r, 62041) == 0 {
		return nil, Deny("season robber locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	if err = e.WarRobberSync(r); err != nil {
		return nil, err
	}
	state, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil {
		return nil, err
	}
	if state.Armies == nil {
		state.Armies = map[int64]*warRobberArmy{}
	}
	if op == "settleRobber" {
		out := state.Results
		if out == nil {
			out = []WarRobberResult{}
		}
		state.Results = []WarRobberResult{}
		return out, writePrivate(r, "war:robber:v1", state)
	}
	if Get(r, 16042) != 12 {
		return nil, Deny("robber season inactive")
	}
	id, city := args.N("robberTid"), args.N("cityTid")
	if op == "fightRobber" {
		id = args.N("targetRobber")
		path := args.A("pathList")
		if len(path) == 0 {
			return nil, Deny("missing robber path")
		}
		city = gameconfig.Number(path[len(path)-1])
	}
	cfg, row := e.Config.Get("WarRobber", id), e.Config.Get("WarCity", city)
	if cfg == nil || row == nil || row.N("map") != Get(r, 71041) {
		return nil, Deny("unknown current robber")
	}
	pos := int64(0)
	for i, v := range row.A("robbers") {
		if gameconfig.Number(v) == id && i < len(row.A("robber_pos")) {
			pos = gameconfig.Number(row.A("robber_pos")[i])
		}
	}
	if pos <= 0 {
		return nil, Deny("robber absent from city")
	}
	owners, err := WarTerritoryOwners(shared, Get(r, 63041))
	if err != nil {
		return nil, err
	}
	owned := owners[city] == g.ID || city == Get(r, 25041)
	if !owned && cfg.N("lv") != 1 {
		return nil, Deny("robber city not held")
	}
	if Get(r, 48041) > e.Sec() && cfg.N("lv") > Get(r, 57041) {
		return nil, Deny("robber rejoin cooldown")
	}
	if op == "sweepRobber" {
		if e.warRobberWonLevel(state) < cfg.N("lv") {
			return nil, Deny("actual victory required for sweep")
		}
		count := args.N("count")
		if err = e.warRobberCost(r, count); err != nil {
			return nil, err
		}
		award := NewAward()
		ids, counts := cfg.A("sweep_reward_item"), cfg.A("sweep_reward_count")
		if len(ids) == 0 || len(ids) != len(counts) {
			return nil, Deny("invalid sweep reward")
		}
		for i, item := range ids {
			n := gameconfig.Number(counts[i])
			if n <= 0 || n > 9007199254740991/count {
				return nil, Deny("sweep reward overflow")
			}
			if err = e.Grant(r, award, gameconfig.Number(item), n*count); err != nil {
				return nil, err
			}
		}
		return award, nil
	}
	if e.warRobberWonLevel(state) >= cfg.N("lv") {
		return nil, Deny("already defeated robber: use sweep")
	}
	if op != "fightRobber" {
		return nil, Deny("unknown robber operation")
	}
	for _, pending := range state.Armies {
		if !pending.Settled && pending.Robber == id {
			return nil, Deny("robber battle already active")
		}
	}
	if len(state.Results) >= 100 {
		return nil, Deny("settle pending robber reports first")
	}
	kind := args.N("soldierType")
	if kind < 1 || kind > 4 || args.N("posTid") != pos {
		return nil, Deny("invalid robber assignment")
	}
	status := Get(r, Key(89041, kind))
	if status != 0 && status != 8 {
		return nil, Deny("robber troops busy")
	}
	count := Get(r, Key(90041, kind))
	if count <= 0 || args.N("count") != count {
		return nil, Deny("actual full troop count required")
	}
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err = e.warMassPath(r, city, path); err != nil {
		return nil, err
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return nil, err
	}
	enemy, err := e.siegeNPCArmy(r, cfg.N("mess_npc_tid"))
	if err != nil {
		return nil, err
	}
	travel := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	fight := e.Config.Constants.N("WAR_GRAB_FIGHT_TIME")
	if travel <= 0 || fight <= 0 {
		return nil, Deny("robber timing missing")
	}
	if err = e.warRobberCost(r, 1); err != nil {
		return nil, err
	}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	npc := e.Config.Get("WarSoldierNpc", cfg.N("mess_npc_tid"))
	if npc == nil || len(npc.A("soldier_tid_list")) == 0 {
		return nil, Deny("missing robber enemy soldier")
	}
	state.Armies[kind] = &warRobberArmy{Robber: id, Pos: pos, WarPersonalArmy: WarPersonalArmy{Kind: kind, UnionID: g.ID, Round: Get(r, 63041), City: city, Start: e.Sec(), Arrival: e.Sec() + travel, End: e.Sec() + travel + fight, ReturnEnd: e.Sec() + 2*travel + fight, State: 1, Path: path, Stats: stats, Enemy: enemy, EnemyTid: gameconfig.Number(npc.A("soldier_tid_list")[0])}}
	r.Set(Key(89041, kind), 1)
	return true, writePrivate(r, "war:robber:v1", state)
}

func WarRobberDrain(r *storage.Role) ([]WarRobberResult, error) {
	s, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil {
		return nil, err
	}
	out := s.Results
	if out == nil {
		out = []WarRobberResult{}
	}
	s.Results = []WarRobberResult{}
	return out, writePrivate(r, "war:robber:v1", s)
}

type WarRobberResultPush struct {
	Account       string
	Kind, Started int64
}

func (p *WarRobberResultPush) SharedAccount() string { return p.Account }
func (p *WarRobberResultPush) Refresh(r *storage.Role) (int, any, error) {
	s, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil {
		return 0, nil, err
	}
	a := s.Armies[p.Kind]
	if a == nil || a.Start != p.Started || a.Battle == nil || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
		return 0, nil, nil
	}
	team := func(role int64, v WarRecordTeam) any {
		return map[string]any{"roleId": role, "power": v.Power, "lossInfo": map[string]any{"soldierTid": v.Tid, "total": v.Total, "injury": v.Hurt, "die": v.Die, "left": v.Left}}
	}
	winner := int64(0)
	if a.Battle.Win {
		winner = r.ID
	}
	pos := a.Pos
	return 80090108, map[string]any{"tid": a.Robber, "type": int64(103), "myTeam": team(r.ID, a.Battle.Own), "enemyTeam": team(0, a.Battle.Enemy), "winRoleId": winner, "defenders": int64(0), "unionId": a.UnionID, "cityTid": a.City, "posTid": pos, "masterId": int64(0)}, nil
}
func WarRobberNotices(r *storage.Role) ([]*WarRobberResultPush, error) {
	s, err := readPrivate[warRobberState](r, "war:robber:v1")
	if err != nil {
		return nil, err
	}
	out := []*WarRobberResultPush{}
	for k, a := range s.Armies {
		if a.Battle != nil && !a.Notified {
			a.Notified = true
			out = append(out, &WarRobberResultPush{r.Account, k, a.Start})
		}
	}
	return out, writePrivate(r, "war:robber:v1", s)
}
