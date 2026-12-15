package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Version 1 starts on first observation. Old HP loss is baseline, never
// attributed to a guessed attacker or imported from construction scores.
type TerritoryDamageMember struct{ Role, Union, Damage, GiantKills, LeaderKills, Attacks int64 }
type TerritoryDamageLedger struct {
	Version, Period, Round, Server, Started int64
	Baseline                                map[int64]int64
	Members                                 map[int64]*TerritoryDamageMember
}
type territoryFieldView struct {
	Period, Round, Server, Group int64
	Active                       bool
}

func (e *Engine) territoryLedger(shared *storage.Role, period, round, server int64) (*TerritoryDamageLedger, string, error) {
	key := fmt.Sprintf("union-area-war:damage-v1:%d:%d", server, round)
	l, err := readPrivate[*TerritoryDamageLedger](shared, key)
	if err != nil {
		return nil, key, err
	}
	if l == nil || l.Period != period {
		l = &TerritoryDamageLedger{Version: 1, Period: period, Round: round, Server: server, Started: e.Sec(), Baseline: map[int64]int64{}, Members: map[int64]*TerritoryDamageMember{}}
	}
	if l.Version != 1 || l.Round != round || l.Server != server || l.Baseline == nil || l.Members == nil {
		return nil, key, Deny("territory damage ledger invalid")
	}
	return l, key, nil
}
func (e *Engine) territoryRecordDamage(shared *storage.Role, s *UnionAreaWarSceneState, role, damage, kills, leaders, beforeHP int64) error {
	l, key, err := e.territoryLedger(shared, s.Period, s.Round, s.ServerID)
	if err != nil {
		return err
	}
	if _, ok := l.Baseline[s.Target]; !ok {
		l.Baseline[s.Target] = beforeHP
	}
	m := l.Members[role]
	if m == nil {
		m = &TerritoryDamageMember{Role: role, Union: s.UnionID}
		l.Members[role] = m
	}
	if m.Union != s.UnionID || damage < 0 || m.Damage > 9007199254740991-damage {
		return Deny("territory damage ownership or range invalid")
	}
	m.Damage += damage
	m.GiantKills += kills
	m.LeaderKills += leaders
	m.Attacks++
	if err = e.territoryPairDamage(shared, s, damage); err != nil {
		return err
	}
	return writePrivate(shared, key, l)
}

func (e *Engine) UnionAreaWarField(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 820 || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory field locked")
	}
	if op == "leave" {
		view, err := readPrivate[*territoryFieldView](actor, "union-area-war:field-view")
		if err != nil {
			return nil, err
		}
		if view != nil {
			view.Active = false
			if err = writePrivate(actor, "union-area-war:field-view", view); err != nil {
				return nil, err
			}
		}
		return map[string]any{}, nil
	}
	if op != "stronghold_list" {
		return nil, Deny("territory field operation unavailable")
	}
	round, phase := e.unionAreaWarStage()
	if phase != 1 && phase != 3 {
		return nil, Deny("territory field phase unavailable")
	}
	server := Get(actor, 1061)
	w, err := e.unionAreaWarWorld(shared, players, server)
	if err != nil {
		return nil, err
	}
	if w.Frozen == 0 {
		return nil, Deny("territory field not frozen")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := unions.ForRole(actor.ID)
	if own == nil || own.Members[actor.ID].Account != actor.Account || own.Members[actor.ID].Joined > w.Period+86400 {
		return nil, Deny("territory field membership required")
	}
	index := -1
	for i, r := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		if r.Union == own.ID && r.Members[actor.ID] == actor.Account {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, Deny("territory field qualification required")
	}
	group := int64(index/7 + 1)
	gid, rankID := args.N("groupId"), args.N("rankId")
	if gid == 0 && rankID == 0 {
		gid, rankID = group, 1
	}
	if gid != group || rankID != 1 {
		return nil, Deny("territory field outside own group")
	}
	if _, err = e.unionAreaWarAdvanceRound(shared, w, players); err != nil {
		return nil, err
	}
	ledger, key, err := e.territoryLedger(shared, w.Period, round, server)
	if err != nil {
		return nil, err
	}
	damage := map[int64]int64{}
	for _, m := range ledger.Members {
		damage[m.Union] += m.Damage
	}
	cities := []*UnionAreaWarCity{}
	entries := []UnionAreaWarEntry{}
	ownAlive := false
	for i, entry := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		if int64(i/7+1) != group {
			continue
		}
		g := unions.Guilds[entry.Union]
		if g == nil {
			return nil, Deny("territory frozen guild unavailable")
		}
		city, er := e.unionAreaWarEnsureCity(shared, w, players, g, &entry)
		if er != nil {
			return nil, er
		}
		if entry.Union == own.ID {
			if round == 3 && !city.Up {
				return nil, Deny("territory final qualification required")
			}
			for _, d := range city.Defenders {
				if d.RoleID == actor.ID {
					ownAlive = true
				}
			}
		}
		if _, ok := ledger.Baseline[entry.Union]; !ok {
			ledger.Baseline[entry.Union] = city.CurHP
		}
		entries = append(entries, entry)
		cities = append(cities, city)
	}
	if !ownAlive {
		return nil, Deny("territory field outside frozen defenders")
	}
	// Combat ranks are local to this ledger version; construction settlement
	// and qualification remain separate, and are never copied into this rank.
	order := append([]UnionAreaWarEntry{}, entries...)
	sort.Slice(order, func(i, j int) bool {
		if damage[order[i].Union] != damage[order[j].Union] {
			return damage[order[i].Union] > damage[order[j].Union]
		}
		return order[i].Union < order[j].Union
	})
	ranks := map[int64]int64{}
	for i, r := range order {
		ranks[r.Union] = int64(i + 1)
	}
	scene, err := readPrivate[*UnionAreaWarSceneState](actor, "union-area-war:scene")
	if err != nil {
		return nil, err
	}
	attackTarget := int64(0)
	rows := []any{}
	for i, city := range cities {
		entry := entries[i]
		if scene != nil && scene.Period == w.Period && scene.Round == round && scene.ServerID == server && scene.UnionID == own.ID && scene.Target == city.UnionID && city.CurHP > 0 {
			attackTarget = city.UnionID
		}
		rows = append(rows, map[string]any{"baseData": map[string]any{"unionId": entry.Union, "name": entry.Name, "flag": entry.Flag, "serverId": entry.ServerID}, "index": int64(i), "hp": city.HP, "curHp": city.CurHP, "lv": city.Level, "damage": damage[entry.Union], "rank": ranks[entry.Union], "topOne": false, "topPlayerName": nil, "roleId": int64(0)})
	}
	if err = writePrivate(shared, key, ledger); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "union-area-war:field-view", &territoryFieldView{Period: w.Period, Round: round, Server: server, Group: group, Active: true}); err != nil {
		return nil, err
	}
	return map[string]any{"groupId": group, "rankId": int64(1), "hasTicket": true, "attackUnionId": attackTarget, "areaList": rows, "rank": ranks[own.ID], "upType": int64(0), "damageStatsVersion": ledger.Version, "damageStatsSince": ledger.Started * 1000}, nil
}
