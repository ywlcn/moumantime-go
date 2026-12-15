package gameplay

import (
	"shiguang/pkg/gameconfig"
	"sort"
)

// LycheeRaceLine reconstructs genuine carriage motion from the configured
// route and crossed cities, without inventing raids, rivals or arrival.
// The fixed input exp is the final prepare-stage construction ledger value.
func (e *Engine) LycheeRaceLine(line, exp, startSec, nowSec int64) (map[string]any, error) {
	return e.lycheeRaceWithBoosts(line, exp, startSec, nowSec, nil)
}

// After the original six selection windows close, assign only free configured
// routes to real enrolled guilds. Stable id order is the documented local draw.
func (e *Engine) lycheeAutoAssign(rr *LycheeRoomRound, season *LycheeSeason, registry *UnionRegistry, start int64) error {
	windows := e.Config.Constants.A("LYCHEE_SELECT_TIME")
	if len(windows) == 0 {
		return Deny("lychee selection schedule missing")
	}
	if e.Sec() < start+gameconfig.Number(windows[len(windows)-1]) {
		return nil
	}
	groups := map[int64][]int64{}
	for id, en := range season.Entrants {
		if registry.Guilds[id] != nil {
			groups[en.GroupIndex] = append(groups[en.GroupIndex], id)
		}
	}
	for _, ids := range groups {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		used := map[int64]bool{}
		for _, id := range ids {
			if r := rr.Unions[id]; r != nil && r.LineID > 0 {
				if used[r.LineID] {
					return Deny("duplicate lychee route state")
				}
				used[r.LineID] = true
			}
		}
		for _, id := range ids {
			r := rr.Unions[id]
			if r == nil {
				r = &LycheeRoomUnion{Players: map[int64]*LycheeRoomPlayer{}}
				rr.Unions[id] = r
			}
			if r.LineID > 0 {
				continue
			}
			for _, route := range e.Config.Tables["LycheeRoute"] {
				if !used[route.N("tid")] {
					r.LineID = route.N("tid")
					used[r.LineID] = true
					season.Entrants[id].LineID = r.LineID
					break
				}
			}
			if r.LineID == 0 {
				return Deny("lychee group exceeds real route capacity")
			}
		}
	}
	return nil
}
