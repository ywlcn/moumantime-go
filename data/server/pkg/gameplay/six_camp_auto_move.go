package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type sixCampAutomaticEvent struct {
	Actor               *storage.Role
	Kind, AtMS, UnionID int64
	State               *SixCampAutomaticGoals
}

func (e *Engine) sixCampNextAutomatic(all map[string]*storage.Role, u *UnionRegistry, v *SixCampWorld) (*sixCampAutomaticEvent, error) {
	var result *sixCampAutomaticEvent
	for _, actor := range all {
		g := u.ForRole(actor.ID)
		if g == nil || v.EnteredUnion[actor.ID] != g.ID {
			continue
		}
		state, err := e.sixCampAutomaticGoals(actor, g.ID)
		if err != nil {
			return nil, err
		}
		military, err := readPrivate[*SixCampMilitaryState](actor, "six-camp:military")
		if err != nil {
			return nil, err
		}
		if military == nil {
			continue
		}
		for kind, ready := range state.ReadyMS {
			if ready <= 0 || Get(actor, Key(32147, kind)) == 0 || Get(actor, Key(37147, kind)) != 0 {
				continue
			}
			at := max(ready, military.Last*1000)
			if Get(actor, Key(19147, kind)) == 0 && Get(actor, 21147) == 0 {
				at = max(at, (military.Last+60-military.Remainder)*1000)
			}
			if at > e.sixCampNowMS() {
				continue
			}
			if result == nil || at < result.AtMS || (at == result.AtMS && (actor.ID < result.Actor.ID || (actor.ID == result.Actor.ID && kind < result.Kind))) {
				result = &sixCampAutomaticEvent{Actor: actor, Kind: kind, AtMS: at, UnionID: g.ID, State: state}
			}
		}
	}
	return result, nil
}
func (e *Engine) sixCampMarkAutomaticHome(actor *storage.Role, unionID, atMS int64) error {
	active := false
	for _, row := range e.Config.Tables["SoldierType"] {
		if Get(actor, Key(32147, row.N("tid"))) != 0 {
			active = true
			break
		}
	}
	if !active {
		return nil
	}
	state, err := e.sixCampAutomaticGoals(actor, unionID)
	if err != nil {
		return err
	}
	homeCity := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
	for _, row := range e.Config.Tables["SoldierType"] {
		kind := row.N("tid")
		if Get(actor, Key(32147, kind)) != 0 && Get(actor, Key(37147, kind)) == 0 && state.ReadyMS[kind] == 0 && e.Config.Get("SixCampTile", Get(actor, Key(44147, kind))).N("city") == homeCity {
			state.ReadyMS[kind] = atMS
		}
	}
	return writePrivate(actor, "six-camp:automatic-goals", state)
}

type SixCampAutomaticGoals struct {
	Period, UnionID  int64
	Targets, ReadyMS map[int64]int64
}

func (e *Engine) sixCampAutomaticGoals(actor *storage.Role, unionID int64) (*SixCampAutomaticGoals, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampAutomaticGoals](actor, "six-camp:automatic-goals")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start || v.UnionID != unionID {
		v = &SixCampAutomaticGoals{Period: start, UnionID: unionID}
	}
	if v.Targets == nil {
		v.Targets = map[int64]int64{}
	}
	if v.ReadyMS == nil {
		v.ReadyMS = map[int64]int64{}
	}
	return v, nil
}
func (e *Engine) sixCampAutomaticPath(actor *storage.Role, kind, target int64) []int64 {
	home := Get(actor, Key(44147, kind))
	city := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
	if e.Config.Get("SixCampTile", home).N("city") != city || home == target || Get(actor, Key(38147, home)) != Get(actor, 26147) {
		return nil
	}
	ids := []int64{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 1 {
			ids = append(ids, row.N("tid"))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		last := path[len(path)-1]
		for _, id := range ids {
			if seen[id] || !sixCampNear(e.Config.Get("SixCampTile", last), e.Config.Get("SixCampTile", id)) {
				continue
			}
			if id != target && Get(actor, Key(38147, id)) != Get(actor, 26147) {
				continue
			}
			next := append(append([]int64{}, path...), id)
			if id == target {
				return next
			}
			seen[id] = true
			queue = append(queue, next)
		}
	}
	return nil
}

func (e *Engine) SixCampAutoMove(shared, actor *storage.Role, activityID, kind int64, enabled bool) (any, error) {
	if enabled {
		if _, err := e.SixCampAutoSummon(shared, actor, activityID, kind, true); err != nil {
			return nil, err
		}
	} else {
		v, u, err := e.sixCampPrepare(shared)
		if err != nil {
			return nil, err
		}
		g := u.ForRole(actor.ID)
		if activityID != SixCampActivityID || g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID || v.Entered[actor.ID] != v.Unions[g.ID].Group || Get(actor, Key(2004, 1034)) == 0 {
			return nil, Deny("six camp current entry required")
		}
		if e.Config.Get("SoldierType", kind) == nil || Get(actor, Key(20147, kind)) == 0 || Get(actor, Key(20147, kind)) != Get(actor, Key(2021, kind)) {
			return nil, Deny("six camp owned synchronized soldier required")
		}
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	state, err := e.sixCampAutomaticGoals(actor, guild.ID)
	if err != nil {
		return nil, err
	}
	if enabled && state.Targets[kind] == 0 {
		marches, er := e.sixCampMarches(shared)
		if er != nil {
			return nil, er
		}
		march := marches.Rows[sixCampMarchKey(actor.ID, kind)]
		if march != nil && len(march.Info.PathList) > 1 {
			state.Targets[kind] = march.Info.PathList[len(march.Info.PathList)-1]
		}
		if state.Targets[kind] == 0 {
			current := Get(actor, Key(44147, kind))
			homeCity := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
			if tile := e.Config.Get("SixCampTile", current); tile != nil && tile.N("mapType") == 1 && tile.N("city") != homeCity {
				state.Targets[kind] = current
			}
		}
		if state.Targets[kind] == 0 {
			return nil, Deny("six camp actual previous destination required")
		}
	}
	actor.Set(Key(32147, kind), enabled)
	state.ReadyMS[kind] = 0
	if enabled && Get(actor, Key(37147, kind)) == 0 {
		homeCity := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
		if e.Config.Get("SixCampTile", Get(actor, Key(44147, kind))).N("city") == homeCity {
			state.ReadyMS[kind] = e.sixCampNowMS()
		}
	}
	if err = writePrivate(actor, "six-camp:automatic-goals", state); err != nil {
		return nil, err
	}
	return nil, nil
}
