package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// WonderlandLight consumes an owned lamp and reveals only previously unknown EVENT
// tiles. Call inside TransactionMany with the world and actor for atomicity.
func (e *Engine) WonderlandLight(world, actor *storage.Role, activity, island int64, pos WonderlandPosition, positions []WonderlandPosition) (*WonderlandChoiceResult, error) {
	// getUserData is also available during the post-activity display period;
	// mutations require the stricter active participant/server/floor contract.
	if _, err := e.WonderlandIslandList(world, actor, activity); err != nil {
		return nil, err
	}
	if pos.X < 0 || pos.Y < 0 || pos.X > 256 || pos.Y > 256 || len(positions) != 5 {
		return nil, Deny("invalid wonderland light positions")
	}
	center := positions[0]
	if center.X < 0 || center.Y < 0 || center.X > 256 || center.Y > 256 {
		return nil, Deny("invalid wonderland light center")
	}
	expected := map[WonderlandPosition]bool{center: true, {center.X, center.Y - 1}: true, {center.X - 1, center.Y}: true, {center.X, center.Y + 1}: true, {center.X + 1, center.Y}: true}
	for _, p := range positions {
		if !expected[p] {
			return nil, Deny("invalid wonderland light cross")
		}
		delete(expected, p)
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period || u.Island != island {
		return nil, Deny("wonderland light unavailable")
	}
	dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy > 1 {
		return nil, Deny("wonderland light must be adjacent")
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
		return nil, Deny("wonderland floor unavailable")
	}
	var current *WonderlandIsland
	for i := range floor.Islands {
		if floor.Islands[i].ID == island {
			current = &floor.Islands[i]
		}
	}
	if current == nil {
		return nil, Deny("wonderland island unavailable")
	}
	known := map[WonderlandPosition]bool{}
	var source *WonderlandLattice
	for i := range current.Lattice {
		c := &current.Lattice[i]
		known[c.Position] = true
		if c.Position == pos {
			source = c
		}
	}
	if source == nil || source.Finish != 0 {
		return nil, Deny("wonderland light already finished or missing")
	}
	event, ok := source.Event.(map[string]any)
	if !ok || gameconfig.Number(event["eventId"]) != 7 || gameconfig.Number(event["findUser"]) != actor.ID {
		return nil, Deny("wonderland light not owned")
	}
	mapID := int64(0)
	for _, r := range e.Config.Tables["WonderlandMap"] {
		if r.N("activity_type") == 251 && r.N("id") == floor.ID {
			mapID = r.N("map")
		}
	}
	terrain := map[WonderlandPosition]int64{}
	for _, r := range e.Config.Tables["WonderlandIsland"] {
		if r.N("activity_type") != 251 || r.N("mapId") != mapID || r.N("id") != island {
			continue
		}
		raw, _ := r["mapParam"].(string)
		for _, v := range strings.Split(raw, "|") {
			bits := strings.Split(v, "=")
			if len(bits) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			xy := strings.Split(bits[0], ",")
			if len(xy) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			x, a := strconv.ParseInt(xy[0], 10, 64)
			y, b := strconv.ParseInt(xy[1], 10, 64)
			k, c := strconv.ParseInt(bits[1], 10, 64)
			if a != nil || b != nil || c != nil {
				return nil, Deny("invalid wonderland terrain")
			}
			terrain[WonderlandPosition{x, y}] = k
		}
	}
	// A border cross may contain off-map arms. The original client asks for
	// confirmation for walls/known cells, so skip those but still consume the lamp.
	if _, ok := terrain[center]; !ok {
		return nil, Deny("wonderland light center outside map")
	}
	source.Finish = 1
	event["finishFlag"] = int64(1)
	cells := []WonderlandLattice{*source}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, err
	}
	results := []any{}
	for _, p := range positions {
		if known[p] || terrain[p] != 3 {
			continue
		}
		result, _, _, er := e.wonderlandExplore(world, actor, activity, p, true)
		if er != nil {
			return nil, er
		}
		data := result.(map[string]any)
		explore := data["exploreResult"].(map[string]any)
		results = append(results, explore)
		cells = append(cells, explore["lattices"].([]WonderlandLattice)...)
		out = data
	}
	book, err = readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	floor = wonderFloorState(book.Groups[u.Group], wonderFloorID(u))
	for i := range floor.Islands {
		if floor.Islands[i].ID == island {
			current = &floor.Islands[i]
		}
	}
	response := map[string]any{"userData": out.(map[string]any)["userData"], "eventData": event, "lightExploreResult": results}
	push := map[string]any{"floorId": floor.ID, "islandId": island, "keyNum": current.Keys, "exploreProgress": current.Progress, "lattices": cells, "opSelf": false}
	return &WonderlandChoiceResult{Response: response, Push: push}, nil
}
