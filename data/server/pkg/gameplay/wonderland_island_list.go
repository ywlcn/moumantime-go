package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type WonderlandIslandSummary struct {
	ID       int64 `json:"isLandId" msgpack:"isLandId"`
	Keys     int64 `json:"keyNum" msgpack:"keyNum"`
	Progress int64 `json:"exploreProgress" msgpack:"exploreProgress"`
}

// Progress is the local weighted ratio of discovered authored EVENT cells,
// scaled to 1000. Discovery is independent of completion or guardian keys.
func (e *Engine) wonderIslandSummary(floor *WonderlandFloor) ([]WonderlandIslandSummary, int64, error) {
	if floor == nil {
		return nil, 0, Deny("wonderland floor unavailable")
	}
	expected, _, err := e.wonderFloor(floor.ID)
	if err != nil {
		return nil, 0, err
	}
	if len(floor.Islands) != len(expected.Islands) {
		return nil, 0, Deny("wonderland island shape mismatch")
	}
	mapID := int64(0)
	for _, r := range e.Config.Tables["WonderlandMap"] {
		if r.N("activity_type") == 251 && r.N("id") == floor.ID {
			mapID = r.N("map")
		}
	}
	rows := []WonderlandIslandSummary{}
	var discovered, total int64
	for i, want := range expected.Islands {
		island := floor.Islands[i]
		if island.ID != want.ID || island.Keys < 0 || island.Keys > 1 {
			return nil, 0, Deny("invalid wonderland island")
		}
		tiles := map[WonderlandPosition]bool{}
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") != 251 || r.N("mapId") != mapID || r.N("id") != island.ID {
				continue
			}
			raw, _ := r["mapParam"].(string)
			for _, cell := range strings.Split(raw, "|") {
				bits := strings.Split(cell, "=")
				if len(bits) != 2 {
					return nil, 0, Deny("invalid wonderland terrain")
				}
				xy := strings.Split(bits[0], ",")
				if len(xy) != 2 {
					return nil, 0, Deny("invalid wonderland terrain")
				}
				x, a := strconv.ParseInt(xy[0], 10, 64)
				y, b := strconv.ParseInt(xy[1], 10, 64)
				kind, c := strconv.ParseInt(bits[1], 10, 64)
				if a != nil || b != nil || c != nil || x < 0 || y < 0 || x > 256 || y > 256 {
					return nil, 0, Deny("invalid wonderland terrain")
				}
				if kind == 3 {
					tiles[WonderlandPosition{x, y}] = true
				}
			}
		}
		if len(tiles) == 0 || len(tiles) > 4096 || len(island.Lattice) > len(tiles) {
			return nil, 0, Deny("invalid wonderland explored cells")
		}
		seen := map[WonderlandPosition]bool{}
		for _, cell := range island.Lattice {
			if !tiles[cell.Position] || seen[cell.Position] {
				return nil, 0, Deny("invalid wonderland discovered position")
			}
			seen[cell.Position] = true
		}
		progress := int64(len(seen)) * 1000 / int64(len(tiles))
		if island.Progress != progress {
			return nil, 0, Deny("wonderland progress mismatch")
		}
		rows = append(rows, WonderlandIslandSummary{ID: island.ID, Keys: island.Keys, Progress: progress})
		discovered += int64(len(seen))
		total += int64(len(tiles))
	}
	if total == 0 {
		return nil, 0, Deny("wonderland floor has no event cells")
	}
	return rows, discovered * 1000 / total, nil
}
func (e *Engine) wonderMaxFloorProgress(g *WonderlandGroup) (int64, error) {
	_, progress, err := e.wonderIslandSummary(wonderFloorState(g, wonderMaxFloor(g)))
	return progress, err
}
func (e *Engine) WonderlandIslandList(world, actor *storage.Role, activity int64) (any, error) {
	p, end, _ := e.activityPeriod()
	if activity != 819 || actor.ID <= 0 || actor.Account == "" || actor.Account == world.Account || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 6160)) == 0 || e.Sec() < p+86400 || e.Sec() >= end {
		return nil, Deny("wonderland island list unavailable")
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Period != p || !u.Entered {
		return nil, Deny("wonderland participant unavailable")
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != p {
		return nil, Deny("wonderland world unavailable")
	}
	g := book.Groups[u.Group]
	if g == nil || g.Members[actor.ID] != actor.Account || g.Union != u.Union || g.Server <= 0 || g.Server != Get(actor, 1061) {
		return nil, Deny("wonderland participant server or group mismatch")
	}
	unions, err := readWonderlandUnions(world, p)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	if u.Union == 0 {
		if guild != nil || u.Group != fmt.Sprintf("p:%d", actor.ID) {
			return nil, Deny("wonderland membership changed")
		}
	} else if guild == nil || guild.ID != u.Union || guild.Members[actor.ID].Account != actor.Account || u.Group != fmt.Sprintf("u:%d", u.Union) {
		return nil, Deny("wonderland membership changed")
	}
	floorID := wonderFloorID(u)
	memberFloor := g.MemberFloors[actor.ID]
	if memberFloor == 0 {
		memberFloor = 1
	}
	if floorID > wonderMaxFloor(g) || floorID != memberFloor {
		return nil, Deny("wonderland participant floor mismatch")
	}
	rows, _, err := e.wonderIslandSummary(wonderFloorState(g, floorID))
	if err != nil {
		return nil, err
	}
	found := false
	for _, r := range rows {
		if r.ID == u.Island {
			found = true
		}
	}
	if !found {
		return nil, Deny("wonderland current island missing")
	}
	return map[string]any{"islandData": rows}, nil
}
