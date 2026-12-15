package gameplay

import "shiguang/pkg/gameconfig"

// The authorized local score is one point per actually discovered tile. It is
// derived from the authoritative world rather than a replayable client counter.
func wonderExplorationScores(g *WonderlandGroup) map[int64]int64 {
	scores := map[int64]int64{}
	add := func(floor *WonderlandFloor) {
		if floor == nil {
			return
		}
		for _, island := range floor.Islands {
			for _, cell := range island.Lattice {
				event, ok := cell.Event.(map[string]any)
				if !ok {
					continue
				}
				id := gameconfig.Number(event["findUser"])
				if id > 0 && g.Members[id] != "" {
					scores[id]++
				}
			}
		}
	}
	add(&g.Floor)
	for id, floor := range g.Floors {
		if id != 1 {
			add(floor)
		}
	}
	return scores
}
