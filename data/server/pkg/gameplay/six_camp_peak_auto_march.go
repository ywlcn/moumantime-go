package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"time"
)

type sixCampPeakAutoEvent struct {
	pid, kind, at int64
	path          []int64
}

// Local rule: repeat the last real manual destination after returning home at full
// strength. A blocked route pauses; disabling cancels future departures, not a march.
func (e *Engine) sixCampPeakAutoPath(v *SixCampPeakMapState, m *SixCampPeakMilitary, t *SixCampPeakTroop) []int64 {
	city := e.Config.Get("SixCampType", m.Camp).N("city")
	if e.Config.Get("SixCampTile", t.Home).N("city") != city || t.Home == t.AutoTarget {
		return nil
	}
	owner := func(id int64) int64 {
		c, er := e.sixCampPeakCanonicalTile(id)
		if er != nil {
			return 0
		}
		if x := v.Tiles[c]; x != nil {
			return x.Camp
		}
		return m.TileCamps[c]
	}
	if owner(t.Home) != m.Camp {
		return nil
	}
	ids := []int64{}
	for _, r := range e.Config.Tables["SixCampTile"] {
		if r.N("mapType") == 2 {
			ids = append(ids, r.N("tid"))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	queue := [][]int64{{t.Home}}
	seen := map[int64]bool{t.Home: true}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		for _, id := range ids {
			if seen[id] || !sixCampNear(e.Config.Get("SixCampTile", path[len(path)-1]), e.Config.Get("SixCampTile", id)) {
				continue
			}
			if id != t.AutoTarget && e.Config.Get("SixCampTile", id).N("ignore_pathFinding") == 0 && owner(id) != m.Camp {
				continue
			}
			next := append(append([]int64{}, path...), id)
			if id == t.AutoTarget {
				return next
			}
			seen[id] = true
			queue = append(queue, next)
		}
	}
	return nil
}
func (e *Engine) sixCampPeakNextAuto(v *SixCampPeakMapState, all map[int64]*SixCampPeakMilitary, players map[string]*storage.Role) (*sixCampPeakAutoEvent, error) {
	var best *sixCampPeakAutoEvent
	for id, m := range all {
		winner, er := e.sixCampPeakUnified(v, m)
		if er != nil {
			return nil, er
		}
		if winner > 0 {
			continue
		}
		actor := players[v.Entered[id].Account]
		items, err := e.sixCampPeakItemDeposit(actor)
		if err != nil {
			return nil, err
		}
		for k, t := range m.Troops {
			if !t.AutoMove || !t.AutoSummon || t.Moving || t.Max <= 0 || t.AutoTarget <= 0 || Get(actor, Key(2021, k)) != t.Tid {
				continue
			}
			path := e.sixCampPeakAutoPath(v, m, t)
			if len(path) < 2 {
				continue
			}
			at := max(max(m.Last, t.ArrivedAt)*1000, max(t.AutoReadyMS, (m.Period+26*3600)*1000))
			// Earlier soldier types consume reserves first, exactly as AutoTick does.
			reserve := m.Reserve
			if items.Enabled && items.Period == m.Period {
				reserve += items.Count
			}
			for other, unit := range m.Troops {
				if other < k && unit.AutoSummon && !unit.Moving && len(e.sixCampPeakAutoPath(v, m, &SixCampPeakTroop{Home: unit.Home, AutoTarget: t.AutoTarget})) > 0 {
					reserve = max(int64(0), reserve-(unit.Max-unit.Count))
				}
			}
			need := max(int64(0), t.Max-t.Count-reserve)
			if need > 0 {
				at = max(at, (m.Last+need*60-m.Remainder)*1000)
			}
			arrival := at
			for _, tile := range path[:len(path)-1] {
				arrival += e.sixCampStepMs(tile, 0)
			}
			if arrival >= (m.Period+144*3600)*1000 {
				continue
			}
			if at > e.sixCampNowMS() || at >= (m.Period+144*3600)*1000 {
				continue
			}
			if best == nil || at < best.at || (at == best.at && (id < best.pid || (id == best.pid && k < best.kind))) {
				best = &sixCampPeakAutoEvent{pid: id, kind: k, at: at, path: path}
			}
		}
	}
	return best, nil
}
func (e *Engine) sixCampPeakDispatchAuto(v *SixCampPeakMapState, m *SixCampPeakMilitary, actor *storage.Role, x *sixCampPeakAutoEvent) error {
	t := m.Troops[x.kind]
	if t.Count < t.Max {
		t.AutoReadyMS = x.at + 60000
		return nil
	}
	path := e.sixCampPeakAutoPath(v, m, t)
	if len(path) < 2 {
		t.AutoReadyMS = x.at + 60000
		return nil
	}
	t.Moving = true
	t.AutoReadyMS = 0
	v.Marches[sixCampMarchKey(actor.ID, x.kind)] = &SixCampMarch{Account: actor.Account, UnionID: m.Union, Group: e.GroupID(), Period: m.Period, Info: SixCampPathInfo{PlayerID: actor.ID, SoldierType: x.kind, CurTile: t.Home, StartMs: x.at, ArriveMs: x.at + e.sixCampStepMs(path[0], 0), PathList: path}}
	clock := *e
	clock.Now = func() time.Time { return time.UnixMilli(x.at) }
	return clock.sixCampPeakApplySpeed(actor, v.Marches[sixCampMarchKey(actor.ID, x.kind)])
}
