package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local peak rule: natural reserves accrue once a minute, then eligible home
// units consume them in soldier-type order. Reserve and troops are one document.
func (e *Engine) sixCampPeakAutoTick(v *SixCampPeakMapState, m *SixCampPeakMilitary, actor *storage.Role, until int64) error {
	home, err := e.sixCampPeakHome(m.Camp)
	if err != nil {
		return err
	}
	canonical, err := e.sixCampPeakCanonicalTile(home)
	if err != nil {
		return err
	}
	camp := m.TileCamps[canonical]
	if tile := v.Tiles[canonical]; tile != nil {
		camp = tile.Camp
	}
	kinds := []int64{}
	var deficit int64
	if camp == m.Camp {
		for k, t := range m.Troops {
			location, er := e.sixCampPeakCanonicalTile(t.Home)
			if er != nil {
				return er
			}
			if t.AutoSummon && !t.Moving && location == canonical && Get(actor, Key(2021, k)) == t.Tid && t.Count < t.Max {
				kinds = append(kinds, k)
				deficit += t.Max - t.Count
			}
		}
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	until = min(until, m.Period+144*3600)
	if until > m.Last {
		elapsed := until - m.Last + m.Remainder
		// Eligible garrison consumes production continuously; do not truncate its
		// share at the reserve cap before applying an offline interval.
		m.Reserve = min(m.Capacity+deficit, m.Reserve+elapsed/60)
		m.Remainder = elapsed % 60
		if m.Reserve >= m.Capacity+deficit {
			m.Remainder = 0
		}
		m.Last = until
	}
	for _, k := range kinds {
		t := m.Troops[k]
		n := min(m.Reserve, t.Max-t.Count)
		if n > 0 {
			if t.Count == 0 {
				t.ArrivedAt = until
			}
			t.Count += n
			m.Reserve -= n
		}
	}
	return e.sixCampPeakConsumeItems(m, actor, kinds, until)
}

func (e *Engine) SixCampPeakAutomatic(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	enabled, ok := args["auto"].(bool)
	if !ok || (op != "setAutoSummon" && op != "setAutoMove") {
		return nil, Deny("invalid peak automatic request")
	}
	if _, err := e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": args.N("activityId"), "floorId": 10000, "groupId": e.GroupID()}); err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	t := m.Troops[args.N("soldierType")]
	if t == nil || t.Tid <= 0 || Get(actor, Key(2021, args.N("soldierType"))) != t.Tid {
		return nil, Deny("peak owned synchronized troop required")
	}
	if op == "setAutoMove" {
		if enabled {
			if t.AutoTarget == 0 {
				return nil, Deny("peak actual previous destination required")
			}
			if e.Config.Get("SixCampTile", t.AutoTarget) == nil {
				return nil, Deny("peak invalid automatic target")
			}
			if _, err = e.SixCampPeakAutomatic(shared, actor, "setAutoSummon", args); err != nil {
				return nil, err
			}
			m, err = e.sixCampPeakMilitary(actor)
			if err != nil {
				return nil, err
			}
			t = m.Troops[args.N("soldierType")]
		}
		t.AutoMove = enabled
		t.AutoReadyMS = 0
		return nil, writePrivate(actor, "six-camp-peak:military", m)
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	if enabled {
		home, er := e.sixCampPeakHome(m.Camp)
		if er != nil {
			return nil, er
		}
		home, er = e.sixCampPeakCanonicalTile(home)
		if er != nil {
			return nil, er
		}
		camp := m.TileCamps[home]
		if tile := v.Tiles[home]; tile != nil {
			camp = tile.Camp
		}
		if camp != m.Camp {
			return nil, Deny("peak home occupied")
		}
	}
	t.AutoSummon = enabled
	if err = e.sixCampPeakAutoTick(v, m, actor, e.Sec()); err != nil {
		return nil, err
	}
	return nil, writePrivate(actor, "six-camp-peak:military", m)
}
