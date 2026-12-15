package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

func wonderlandFundDefinition() ActivityDefinition {
	return activityDefinitionByID(819)
}
func wonderlandFundPresentation(common map[string]any) {
	for _, v := range common["mallConfig"].([]any) {
		row := v.(map[string]any)
		mall := row["mallTempMsg"].(map[string]any)
		id := mall["id"].(int64)
		row["fundParam"] = fmt.Sprintf("%d|7|%d|100", id, id*100)
		mall["name"] = []string{"", "仙境高级基金", "仙境豪华基金"}[id]
	}
	for _, v := range common["conditionConfig"].([]any) {
		v.(map[string]any)["desc"] = "本期探索 {0} 格"
	}
}
func (e *Engine) wonderBatchPositions(u *WonderlandUser, positions []WonderlandPosition) bool {
	if len(positions) != 9 {
		return false
	}
	t := positions[0]
	if t.X < 0 || t.Y < 0 || t.X > 256 || t.Y > 256 {
		return false
	}
	dx, dy := t.X-u.Position.X, t.Y-u.Position.Y
	if dx*dx+dy*dy != 1 {
		return false
	}
	minx, maxx, miny, maxy := t.X-1, t.X+1, t.Y-1, t.Y+1
	if dx == -1 {
		minx = t.X - 2
		maxx = t.X
	}
	if dx == 1 {
		minx = t.X
		maxx = t.X + 2
	}
	if dy == -1 {
		miny = t.Y - 2
		maxy = t.Y
	}
	if dy == 1 {
		miny = t.Y
		maxy = t.Y + 2
	}
	seen := map[WonderlandPosition]bool{}
	for _, pos := range positions {
		if seen[pos] || pos.X < minx || pos.X > maxx || pos.Y < miny || pos.Y > maxy {
			return false
		}
		seen[pos] = true
	}
	return true
}
func (e *Engine) wonderBatchTile(world, actor *storage.Role, pos WonderlandPosition) (bool, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return false, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return false, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil {
		return false, Deny("batch floor unavailable")
	}
	for _, island := range floor.Islands {
		if island.ID == u.Island {
			for _, cell := range island.Lattice {
				if cell.Position == pos {
					return false, nil
				}
			}
		}
	}
	mapID := int64(0)
	for _, row := range e.Config.Tables["WonderlandMap"] {
		if row.N("activity_type") == 251 && row.N("id") == floor.ID {
			mapID = row.N("map")
		}
	}
	for _, row := range e.Config.Tables["WonderlandIsland"] {
		if row.N("activity_type") != 251 || row.N("id") != u.Island || row.N("mapId") != mapID {
			continue
		}
		raw, _ := row["mapParam"].(string)
		for _, v := range strings.Split(raw, "|") {
			bits := strings.Split(v, "=")
			if len(bits) != 2 {
				continue
			}
			xy := strings.Split(bits[0], ",")
			if len(xy) != 2 {
				continue
			}
			x, _ := strconv.ParseInt(xy[0], 10, 64)
			y, _ := strconv.ParseInt(xy[1], 10, 64)
			if pos == (WonderlandPosition{x, y}) {
				return bits[1] == "3", nil
			}
		}
	}
	return false, nil
}

// Batch is the client's forward 3x3 rectangle. Walls and discovered cells are
// skipped. Each new authored event costs one energy and retains normal events.
func (e *Engine) WonderlandBatch(world, actor *storage.Role, activity int64, positions []WonderlandPosition) (any, map[string]int64, any, error) {
	deny := func(s string) (any, map[string]int64, any, error) { return nil, nil, nil, Deny(s) }
	if activity != 819 {
		return deny("invalid batch activity")
	}
	recipients, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, nil, err
	}
	if !e.wonderBatchPositions(u, positions) {
		return deny("invalid batch rectangle")
	}
	progress, err := e.activityProgress(actor, 819)
	if err != nil {
		return nil, nil, nil, err
	}
	if !progress.Tiers[1] && !progress.Tiers[2] {
		return deny("wonderland helper fund required")
	}
	first, err := e.wonderBatchTile(world, actor, positions[0])
	if err != nil {
		return nil, nil, nil, err
	}
	if !first {
		return deny("batch start not explorable")
	}
	if err = e.WonderlandRecoverItem(actor); err != nil {
		return nil, nil, nil, err
	}
	if Get(actor, Key(13005, 170120)) < 1 {
		return deny("batch energy insufficient")
	}
	results := []any{}
	cells := []WonderlandLattice{}
	var data any
	for _, pos := range positions {
		valid, er := e.wonderBatchTile(world, actor, pos)
		if er != nil {
			return nil, nil, nil, er
		}
		if !valid {
			continue
		}
		if Get(actor, Key(13005, 170120)) < 1 {
			break
		}
		out, _, _, er := e.wonderlandExploreMode(world, actor, activity, pos, false, true)
		if er != nil {
			return nil, nil, nil, er
		}
		reply := out.(map[string]any)
		result := reply["exploreResult"].(map[string]any)
		results = append(results, result)
		cells = append(cells, result["lattices"].([]WonderlandLattice)...)
		data = reply["userData"]
	}
	if len(results) == 0 {
		return deny("batch has no discovery")
	}
	data.(map[string]any)["energy"] = Get(actor, Key(13005, 170120))
	summary, err := readPrivate[*WonderlandAutoSummary](actor, "wonderland:auto-summary:v1")
	if err != nil {
		return nil, nil, nil, err
	}
	if summary == nil || summary.Period != u.Period {
		summary = &WonderlandAutoSummary{Period: u.Period, Rows: []any{}}
	}
	summary.Rows = append(summary.Rows, results...)
	if len(summary.Rows) > 100 {
		summary.Rows = summary.Rows[len(summary.Rows)-100:]
	}
	if err = writePrivate(actor, "wonderland:auto-summary:v1", summary); err != nil {
		return nil, nil, nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, nil, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorID(u)
	for account, id := range recipients {
		f := g.MemberFloors[id]
		if f == 0 {
			f = 1
		}
		if f != floor {
			delete(recipients, account)
		}
	}
	return map[string]any{"userData": data, "exploreResult": results}, recipients, map[string]any{"floorId": floor, "islandId": u.Island, "lattices": cells, "opSelf": false}, nil
}

func (e *Engine) WonderlandHelperAllowed(r *storage.Role) error {
	if Get(r, Key(2004, 6160)) == 0 || !e.activityOpen() {
		return Deny("wonderland helper unavailable")
	}
	p, err := e.activityProgress(r, 819)
	if err != nil {
		return err
	}
	if !p.Tiers[1] && !p.Tiers[2] {
		return Deny("wonderland helper fund required")
	}
	return nil
}
