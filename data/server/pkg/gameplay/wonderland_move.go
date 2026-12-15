package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// Movement never enrolls a player or discovers tiles. Cross-island movement is
// limited to authored entry tiles; same-island movement follows cardinal paths.
func (e *Engine) WonderlandMove(world, actor *storage.Role, activity, island int64, pos WonderlandPosition) (any, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return nil, Deny("wonderland not entered")
	}
	if pos.X < 0 || pos.Y < 0 || pos.X > 256 || pos.Y > 256 {
		return nil, Deny("invalid wonderland position")
	}
	out, err := e.WonderlandFoundation(world, actor, "getUserData", activity)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil {
		return nil, Deny("wonderland player floor unavailable")
	}
	found := false
	for _, s := range floor.Islands {
		if s.ID == island {
			found = true
		}
	}
	if !found {
		return nil, Deny("wonderland island unavailable")
	}
	mapID := int64(0)
	for _, r := range e.Config.Tables["WonderlandMap"] {
		if r.N("activity_type") == 251 && r.N("id") == floor.ID {
			mapID = r.N("map")
		}
	}
	tiles := map[WonderlandPosition]int64{}
	for _, r := range e.Config.Tables["WonderlandIsland"] {
		if r.N("activity_type") != 251 || r.N("mapId") != mapID || r.N("id") != island {
			continue
		}
		raw, ok := r["mapParam"].(string)
		if !ok {
			return nil, Deny("wonderland terrain unavailable")
		}
		for _, cell := range strings.Split(raw, "|") {
			bits := strings.Split(cell, "=")
			if len(bits) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			xy := strings.Split(bits[0], ",")
			if len(xy) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			x, a := strconv.ParseInt(xy[0], 10, 64)
			y, b := strconv.ParseInt(xy[1], 10, 64)
			kind, c := strconv.ParseInt(bits[1], 10, 64)
			if a != nil || b != nil || c != nil || x < 0 || y < 0 || x > 256 || y > 256 || kind < 0 || kind > 4 || len(tiles) >= 4096 {
				return nil, Deny("invalid wonderland terrain")
			}
			tiles[WonderlandPosition{x, y}] = kind
		}
	}
	discovered := map[WonderlandPosition]bool{}
	for _, s := range floor.Islands {
		if s.ID == island {
			for _, c := range s.Lattice {
				if c.Finish == 1 || wonderBoxWalkable(floor, s.ID, c) {
					discovered[c.Position] = true
				}
			}
		}
	}
	walk := func(p WonderlandPosition) bool {
		k := tiles[p]
		return k == 1 || k == 2 || k == 4 || k == 3 && discovered[p]
	}
	if !walk(pos) {
		return nil, Deny("wonderland destination blocked")
	}
	if u.Island != island {
		if tiles[pos] != 4 {
			return nil, Deny("wonderland island entry required")
		}
	} else {
		queue := []WonderlandPosition{u.Position}
		seen := map[WonderlandPosition]bool{u.Position: true}
		reachable := false
		for len(queue) > 0 {
			p := queue[0]
			queue = queue[1:]
			if p == pos {
				reachable = true
				break
			}
			for _, d := range []WonderlandPosition{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				n := WonderlandPosition{p.X + d.X, p.Y + d.Y}
				if !seen[n] && walk(n) {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
		if !reachable {
			return nil, Deny("wonderland path blocked")
		}
	}
	u.Position = pos
	u.Island = island
	if err = writePrivate(actor, wonderUserKey, u); err != nil {
		return nil, err
	}
	data := out.(map[string]any)["userData"].(map[string]any)
	data["position"] = pos
	data["isLand"] = island
	return map[string]any{"userData": data}, nil
}
