package gameplay

import (
	"errors"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampPeakTroop struct {
	PreTeam                          bool
	Tid, Count, Max, Home, ArrivedAt int64
	Moving                           bool
	AutoSummon                       bool
	AutoMove                         bool
	AutoTarget, AutoReadyMS          int64
}
type SixCampPeakMilitary struct {
	Command                                                                      *SixCampCommand
	TaskAllFinished                                                              bool
	TaskGuideShown                                                               bool
	Merit                                                                        int64
	SpeedUsed, SpeedShown                                                        int64
	Period, Union, Camp, Leader, Age, Reserve, Capacity, Last, Remainder, SyncCD int64
	Troops                                                                       map[int64]*SixCampPeakTroop
	TileCamps                                                                    map[int64]int64
}
type SixCampPeakEntry struct {
	Account         string
	Union, LastPing int64
}
type SixCampPeakMapState struct {
	MapRecords  []SixCampMapRecord
	UnifiedCamp int64
	Reports     SixCampReportBook
	Defenders   map[int64][]int64
	Battles     map[int64]*SixCampBattleRecord
	Marches     map[string]*SixCampMarch
	Period      int64
	Entered     map[int64]SixCampPeakEntry
	Tiles       map[int64]*SixCampTileState
}

func (e *Engine) sixCampPeakMilitary(actor *storage.Role) (*SixCampPeakMilitary, error) {
	start, _, _ := e.activityPeriod()
	m, err := readPrivate[*SixCampPeakMilitary](actor, "six-camp-peak:military")
	if err != nil {
		return nil, err
	}
	if m == nil || m.Period != start {
		m = &SixCampPeakMilitary{Period: start, Last: e.Sec(), Troops: map[int64]*SixCampPeakTroop{}}
	}
	if m.Troops == nil {
		m.Troops = map[int64]*SixCampPeakTroop{}
	}
	if m.Reserve < 0 || m.Capacity < 0 || m.Reserve > m.Capacity {
		return nil, errors.New("invalid persisted peak reserves")
	}
	if m.SpeedUsed < 0 || m.SpeedShown < 0 || m.SpeedShown > m.SpeedUsed {
		return nil, errors.New("invalid persisted peak speed count")
	}
	for _, troop := range m.Troops {
		if troop == nil || troop.Count < 0 || troop.Max < troop.Count {
			return nil, errors.New("invalid persisted peak troop")
		}
	}
	return m, nil
}
func (e *Engine) sixCampPeakMilitaryTick(m *SixCampPeakMilitary) {
	if e.Sec() <= m.Last {
		return
	}
	until := min(e.Sec(), m.Period+144*3600)
	if until <= m.Last {
		return
	}
	elapsed := until - m.Last + m.Remainder
	m.Reserve = min(m.Capacity, m.Reserve+elapsed/60)
	m.Remainder = elapsed % 60
	if m.Reserve >= m.Capacity {
		m.Remainder = 0
	}
	m.Last = until
}
func (e *Engine) sixCampPeakMap(shared *storage.Role) (*SixCampPeakMapState, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampPeakMapState](shared, "six-camp-peak:map")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampPeakMapState{Period: start}
	}
	if v.Entered == nil {
		v.Entered = map[int64]SixCampPeakEntry{}
	}
	if v.Marches == nil {
		v.Marches = map[string]*SixCampMarch{}
	}
	if v.Tiles == nil {
		v.Tiles = map[int64]*SixCampTileState{}
	}
	return v, nil
}
func (e *Engine) sixCampPeakHome(camp int64) (int64, error) {
	cfg := e.Config.Get("SixCampType", camp)
	if cfg == nil || cfg.N("mapType") != 2 {
		return 0, Deny("invalid peak camp")
	}
	var home int64
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 2 && row.N("city") == cfg.N("city") && (home == 0 || row.N("tid") < home) {
			home = row.N("tid")
		}
	}
	if home == 0 {
		return 0, Deny("peak home missing")
	}
	return home, nil
}

func (e *Engine) SixCampPeakMapCommand(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	switch op {
	case "enter", "ping", "syncPower", "summon", "useCavalryItem":
	default:
		return nil, Deny("unsupported peak map operation")
	}
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": args.N("activityId")})
	if err != nil {
		return nil, err
	}
	out := base.(map[string]any)
	rank := out["selfRank"].(int64)
	qualified := rank > 0 && rank <= 12
	start, _, _ := e.activityPeriod()
	active := e.Sec() >= start+24*3600 && e.Sec() < start+144*3600
	if !qualified {
		return nil, Deny("peak frozen participant required")
	}
	if !active {
		return nil, Deny("peak map phase closed")
	}
	if (op == "enter" || op == "ping" || op == "getGroupList") && (args.N("floorId") != 10000 || args.N("groupId") != e.GroupID()) {
		return nil, Deny("invalid peak group")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("peak current union required")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	if players != nil {
		err = e.SixCampPeakBattleClock(shared, players)
	} else {
		err = e.SixCampPeakMarchSync(shared, actor)
	}
	if err != nil {
		return nil, err
	}
	v, err = e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	camp := int64(100) + rank
	home, err := e.sixCampPeakHome(camp)
	if err != nil {
		return nil, err
	}
	camps, tiles := []any{}, []any{}
	cityCamps := map[int64]int64{}
	for i, c := range roster.Candidates {
		if i >= 12 {
			break
		}
		guild := u.Guilds[c.UnionID]
		if guild == nil || len(guild.Members) == 0 {
			continue
		}
		kind := int64(101 + i)
		cfg := e.Config.Get("SixCampType", kind)
		if cfg == nil || cfg.N("mapType") != 2 {
			return nil, Deny("peak static camp missing")
		}
		cityCamps[cfg.N("city")] = kind
		camps = append(camps, map[string]any{"type": kind, "unionId": guild.ID, "unionName": guild.Name, "name": guild.Name, "flag": guild.Flag, "leaderId": guild.Leader, "score": int64(0)})
	}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 2 {
			tiles = append(tiles, map[string]any{"tileTid": row.N("tid"), "camp": cityCamps[row.N("city")]})
		}
	}
	sort.Slice(tiles, func(i, j int) bool {
		return tiles[i].(map[string]any)["tileTid"].(int64) < tiles[j].(map[string]any)["tileTid"].(int64)
	})
	if op == "enter" {
		m.SpeedShown = m.SpeedUsed
		if m.Union != g.ID {
			m = &SixCampPeakMilitary{Period: start, Last: e.Sec(), Troops: map[int64]*SixCampPeakTroop{}}
		}
		m.Union, m.Camp, m.Leader, m.Age = g.ID, camp, g.Leader, Get(actor, 5001)
		v.Entered[actor.ID] = SixCampPeakEntry{Account: actor.Account, Union: g.ID, LastPing: e.Sec()}
	}
	entry, entered := v.Entered[actor.ID]
	if !entered || entry.Union != g.ID || m.Union != g.ID {
		return nil, Deny("enter peak map first")
	}
	for _, raw := range tiles {
		row := raw.(map[string]any)
		id, _ := e.sixCampPeakCanonicalTile(row["tileTid"].(int64))
		if tile := v.Tiles[id]; tile != nil {
			row["camp"] = tile.Camp
		}
	}
	m.TileCamps = map[int64]int64{}
	for _, raw := range tiles {
		row := raw.(map[string]any)
		m.TileCamps[row["tileTid"].(int64)] = row["camp"].(int64)
	}
	if err = e.sixCampPeakAutoTick(v, m, actor, e.Sec()); err != nil {
		return nil, err
	}
	save := func(data any) (any, error) {
		if er := writePrivate(actor, "six-camp-peak:military", m); er != nil {
			return nil, er
		}
		if er := writePrivate(shared, "six-camp-peak:map", v); er != nil {
			return nil, er
		}
		return data, nil
	}
	switch op {
	case "enter":
		v.UnifiedCamp, err = e.sixCampPeakUnified(v, m)
		if err != nil {
			return nil, err
		}
		mine, states := []any{}, []any{}
		for k, t := range m.Troops {
			if march := v.Marches[sixCampMarchKey(actor.ID, k)]; march != nil {
				mine = append(mine, march.Info)
			} else {
				mine = append(mine, SixCampPathInfo{PlayerID: actor.ID, SoldierType: k, CurTile: t.Home, PathList: []int64{}})
			}
		}
		for _, raw := range tiles {
			states = append(states, map[string]any{"tileTid": raw.(map[string]any)["tileTid"], "inFight": false})
		}
		return save(map[string]any{"teamPathList": e.sixCampPeakOtherPaths(v, u, actor.ID), "tileInfoList": tiles, "myTeamList": mine, "tileStateList": states, "campInfoList": camps, "fightStartTime": (start + 26*3600) * 1000, "backHome": v.UnifiedCamp > 0, "firstSync": len(m.Troops) == 0, "flyGeneralInfoList": []any{}, "floorId": int64(10000), "groupId": e.GroupID()})
	case "ping":
		entry.LastPing = e.Sec()
		v.Entered[actor.ID] = entry
		return save(nil)
	case "syncPower":
		for _, t := range m.Troops {
			if t.Moving {
				return nil, Deny("peak power sync while moving")
			}
		}
		if e.Sec() < m.SyncCD {
			return nil, Deny("peak power sync cooldown")
		}
		var total int64
		for _, kind := range e.Config.Tables["SoldierType"] {
			k := kind.N("tid")
			id := Get(actor, Key(2021, k))
			cfg := e.Config.Get("Soldier", id)
			if cfg == nil || cfg.N("type") != k {
				if prior := m.Troops[k]; prior != nil && prior.Count > 0 {
					return nil, Deny("peak existing soldiers require ownership")
				}
				delete(m.Troops, k)
				continue
			}
			n := max(int64(1), int64(math.Sqrt(float64(max(int64(0), Get(actor, Key(55099, k)))))))
			t := m.Troops[k]
			if t == nil {
				t = &SixCampPeakTroop{Home: home}
				m.Troops[k] = t
			}
			if t.Count > n {
				return nil, Deny("peak new capacity below existing troops")
			}
			t.Tid, t.Max = id, n
			total += n
		}
		if total == 0 {
			return nil, Deny("no owned peak soldier")
		}
		if m.Reserve > total*10 {
			return nil, Deny("peak capacity below current reserves")
		}
		m.Capacity = total * 10
		m.SyncCD = e.Sec() + 60
		m.Age = Get(actor, 5001)
		return save(nil)
	case "summon":
		list := args.A("summonList")
		if len(list) == 0 || len(list) > len(e.Config.Tables["SoldierType"]) {
			return nil, Deny("invalid peak summons")
		}
		seen := map[int64]bool{}
		var cost int64
		for _, raw := range list {
			x, ok := raw.(map[string]any)
			if !ok || len(x) != 2 {
				return nil, Deny("invalid peak summon row")
			}
			row := gameconfig.Row(x)
			k, n := row.N("soldierType"), row.N("count")
			t := m.Troops[k]
			if seen[k] || t == nil || t.Moving || n < 0 || n > t.Max-t.Count || Get(actor, Key(2021, k)) != t.Tid {
				return nil, Deny("invalid peak summon ownership or capacity")
			}
			seen[k] = true
			cost += n
		}
		if cost == 0 {
			winner, er := e.sixCampPeakUnified(v, m)
			if er != nil {
				return nil, er
			}
			count, er := e.sixCampPeakHomeArmy(m, actor)
			if er != nil {
				return nil, er
			}
			if winner == m.Camp && winner > 0 && count > 0 {
				return save(nil)
			}
		}
		if cost <= 0 || cost > m.Reserve {
			return nil, Deny("insufficient peak reserve")
		}
		for _, raw := range list {
			row := gameconfig.Row(raw.(map[string]any))
			troop := m.Troops[row.N("soldierType")]
			if troop.Count == 0 {
				troop.ArrivedAt = e.Sec()
			}
			troop.Count += row.N("count")
		}
		m.Reserve -= cost
		return save(nil)
	case "useCavalryItem":
		n := args.N("useCount")
		if n <= 0 || n > m.Capacity-m.Reserve {
			return nil, Deny("invalid peak reserve item count")
		}
		if er := Spend(actor, 110193, n); er != nil {
			return nil, er
		}
		m.Reserve += n
		return save(nil)

	}
	return nil, Deny("unsupported peak map operation")
}

// Wire-only projection. No Set is ever called on the actual role.
func (e *Engine) SixCampPeakAttributes(actor *storage.Role) ([]any, error) {
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	view := &storage.Role{Attributes: map[string]any{}}
	view.Set(26147, m.Camp)
	view.Set(15147, m.Age)
	view.Set(27147, m.Leader)
	sixCampPeakProjectCommand(view, m.Command)
	view.Set(30147, 1)
	view.Set(21147, m.Reserve)
	hunt, err := e.sixCampPeakHuntState(actor)
	if err != nil {
		return nil, err
	}
	view.Set(36147, max(int64(0), m.Merit/100-hunt.Used))
	view.Set(25147, m.Capacity)
	view.Set(22147, m.Last)
	view.Set(2147, m.SyncCD)
	view.Set(Key(63147, 815), m.TaskGuideShown)
	view.Set(76147, m.TaskAllFinished)
	view.Set(Key(13147, m.Period*1000), m.SpeedShown)
	view.Set(17147, 0)
	view.Set(18147, m.Last)
	speed, err := e.sixCampPeakSpeedDeposit(actor)
	if err != nil {
		return nil, err
	}
	view.Set(33147, speed.Count)
	view.Set(34147, speed.Threshold)
	view.Set(11147, speed.Index)
	view.Set(35147, speed.Enabled && speed.Period == m.Period)
	items, err := e.sixCampPeakItemDeposit(actor)
	if err != nil {
		return nil, err
	}
	view.Set(48147, items.Enabled && items.Period == m.Period)
	view.Set(14147, items.Count)
	for tile, camp := range m.TileCamps {
		view.Set(Key(38147, tile), camp)
		view.Set(Key(41147, tile), false)
	}
	// Native soldier-cell initial listeners read a tile even for unowned slots.
	defaultHome := int64(0)
	if m.Camp > 0 {
		defaultHome, err = e.sixCampPeakHome(m.Camp)
		if err != nil {
			return nil, err
		}
	}
	for _, kind := range e.Config.Tables["SoldierType"] {
		k := kind.N("tid")
		t := m.Troops[k]
		if t == nil {
			t = &SixCampPeakTroop{}
		}
		displayHome := t.Home
		if displayHome == 0 {
			displayHome = defaultHome
		}
		for key, v := range map[int64]any{Key(19147, k): t.Count, Key(20147, k): t.Tid, Key(23147, k): t.Max, Key(44147, k): displayHome, Key(37147, k): peakMoving(t.Moving), Key(31147, k): t.AutoSummon, Key(32147, k): t.AutoMove} {
			view.Set(key, v)
		}
	}
	return view.Snapshot()
}
