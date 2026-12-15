package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// All actual configured peak cities must have the same current owner. This is
// derived from real tile ownership; mere passage of time never grants victory.
func (e *Engine) sixCampPeakUnified(v *SixCampPeakMapState, m *SixCampPeakMilitary) (int64, error) {
	seen := map[int64]bool{}
	var winner int64
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") != 2 || row.N("city") <= 0 || seen[row.N("city")] {
			continue
		}
		seen[row.N("city")] = true
		id, er := e.sixCampPeakCanonicalTile(row.N("tid"))
		if er != nil {
			return 0, er
		}
		camp := m.TileCamps[id]
		if x := v.Tiles[id]; x != nil {
			camp = x.Camp
		}
		if camp <= 0 {
			return 0, nil
		}
		if winner == 0 {
			winner = camp
		} else if winner != camp {
			return 0, nil
		}
	}
	if len(seen) == 0 {
		return 0, nil
	}
	return winner, nil
}
func (e *Engine) sixCampPeakHomeArmy(m *SixCampPeakMilitary, actor *storage.Role) (int64, error) {
	city := e.Config.Get("SixCampType", m.Camp).N("city")
	var count int64
	for k, t := range m.Troops {
		if t.Count <= 0 {
			continue
		}
		if Get(actor, Key(2021, k)) != t.Tid || t.Moving || e.Config.Get("SixCampTile", t.Home).N("city") != city {
			return 0, Deny("peak troops must be owned and idle at home")
		}
		if count > 9007199254740991-t.Count {
			return 0, Deny("peak demobilization overflow")
		}
		count += t.Count
	}
	return count, nil
}
func (e *Engine) SixCampPeakBackHome(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if _, err := e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": args.N("activityId"), "floorId": 10000, "groupId": e.GroupID()}); err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	winner, err := e.sixCampPeakUnified(v, m)
	if err != nil {
		return nil, err
	}
	if winner != m.Camp || winner == 0 || e.Sec() < m.Period+26*3600 {
		return nil, Deny("peak map not unified by current camp")
	}
	count, err := e.sixCampPeakHomeArmy(m, actor)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return nil, Deny("peak no soldiers to demobilize")
	}
	// Native MILITARY_EXPLOIT 1|1: one spent soldier grants one non-ranked merit.
	if err = e.sixCampPeakGrantMerit(actor, count); err != nil {
		return nil, err
	}
	for k, t := range m.Troops {
		t.Count = 0
		t.AutoSummon = false
		t.AutoMove = false
		t.AutoReadyMS = 0
		delete(v.Marches, sixCampMarchKey(actor.ID, k))
	}
	if err = writePrivate(actor, "six-camp-peak:military", m); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
		return nil, err
	}
	return map[string]any{"score": count}, nil
}
