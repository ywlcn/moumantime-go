package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

const (
	wonderBoxTimes       int64 = 1
	wonderBoxFinderTimes int64 = 1
	wonderBoxEnergy      int64 = 0
)

type WonderlandBoxReceipt struct {
	Player  int64
	Account string
}

// Created only with a new full authored rectangle. It is never backfilled from
// arbitrary event5 cells, and is not serialized into the public floor protocol.
type WonderlandBoxGroup struct {
	Version, Island, Finder, Server int64
	Account                         string
	Positions                       []WonderlandPosition
	Opened                          map[string]WonderlandBoxReceipt
}

func wonderBoxPositionKey(p WonderlandPosition) string { return fmt.Sprintf("%d,%d", p.X, p.Y) }
func wonderBoxMember(floor *WonderlandFloor, island int64, pos WonderlandPosition) bool {
	if floor == nil || floor.BoxGroup == nil {
		return false
	}
	b := floor.BoxGroup
	if b.Version != 1 || b.Island != island || b.Finder <= 0 || b.Account == "" || b.Server <= 0 || len(b.Positions) != 24 {
		return false
	}
	first := b.Positions[0]
	found := false
	for i, p := range b.Positions {
		if p.X != first.X+int64(i%6) || p.Y != first.Y+int64(i/6) {
			return false
		}
		if p == pos {
			found = true
		}
	}
	return found
}
func wonderBoxWalkable(floor *WonderlandFloor, island int64, cell WonderlandLattice) bool {
	if !wonderBoxMember(floor, island, cell.Position) {
		return false
	}
	ev, ok := cell.Event.(map[string]any)
	return ok && gameconfig.Number(ev["eventId"]) == 5 && gameconfig.Number(ev["findUser"]) == floor.BoxGroup.Finder
}
func (e *Engine) wonderGenerateBoxes(floor *WonderlandFloor, island *WonderlandIsland, actor *storage.Role, target WonderlandPosition, mapID int64) ([]WonderlandLattice, error) {
	if floor.BoxGroup != nil {
		return nil, nil
	}
	for _, s := range floor.Islands {
		for _, c := range s.Lattice {
			if ev, ok := c.Event.(map[string]any); ok && gameconfig.Number(ev["eventId"]) == 5 {
				return nil, nil
			}
		}
	}
	terrain := map[WonderlandPosition]bool{}
	for _, r := range e.Config.Tables["WonderlandIsland"] {
		if r.N("activity_type") != 251 || r.N("mapId") != mapID || r.N("id") != island.ID {
			continue
		}
		raw, _ := r["mapParam"].(string)
		for _, v := range strings.Split(raw, "|") {
			parts := strings.Split(v, "=")
			if len(parts) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			xy := strings.Split(parts[0], ",")
			if len(xy) != 2 {
				return nil, Deny("invalid wonderland terrain")
			}
			x, a := strconv.ParseInt(xy[0], 10, 64)
			y, b := strconv.ParseInt(xy[1], 10, 64)
			if a != nil || b != nil {
				return nil, Deny("invalid wonderland terrain")
			}
			if parts[1] == "3" {
				terrain[WonderlandPosition{x, y}] = true
			}
		}
	}
	for _, c := range island.Lattice {
		delete(terrain, c.Position)
	}
	for y := target.Y - 3; y <= target.Y; y++ {
		for x := target.X - 5; x <= target.X; x++ {
			positions := []WonderlandPosition{}
			valid := true
			for dy := int64(0); dy < 4; dy++ {
				for dx := int64(0); dx < 6; dx++ {
					p := WonderlandPosition{x + dx, y + dy}
					if !terrain[p] {
						valid = false
					}
					positions = append(positions, p)
				}
			}
			if !valid {
				continue
			}
			floor.BoxGroup = &WonderlandBoxGroup{Version: 1, Island: island.ID, Finder: actor.ID, Account: actor.Account, Server: Get(actor, 1061), Positions: positions, Opened: map[string]WonderlandBoxReceipt{}}
			cells := make([]WonderlandLattice, 0, 24)
			for _, p := range positions {
				cells = append(cells, WonderlandLattice{Position: p, Finish: 0, Event: map[string]any{"eventId": int64(5), "userId": actor.ID, "findUser": actor.ID, "isLandId": island.ID, "position": []WonderlandPosition{p}, "finishFlag": int64(0), "box": map[string]any{"userId": int64(0), "reward": NewAward()}}})
			}
			return cells, nil
		}
	}
	return nil, nil
}

func (e *Engine) WonderlandOpenBox(world, actor *storage.Role, activity, island int64, pos WonderlandPosition) (*WonderlandChoiceResult, error) {
	if _, er := e.WonderlandIslandList(world, actor, activity); er != nil {
		return nil, er
	}
	if pos.X < 0 || pos.Y < 0 || pos.X > 256 || pos.Y > 256 {
		return nil, Deny("invalid wonderland box position")
	}
	u, er := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if er != nil {
		return nil, er
	}
	if u.Island != island {
		return nil, Deny("wonderland box island mismatch")
	}
	dx, dy := u.Position.X-pos.X, u.Position.Y-pos.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy > 1 {
		return nil, Deny("wonderland box must be adjacent")
	}
	book, er := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if er != nil {
		return nil, er
	}
	floor := wonderFloorState(book.Groups[u.Group], wonderFloorID(u))
	if !wonderBoxMember(floor, island, pos) || floor.BoxGroup.Server != Get(actor, 1061) {
		return nil, Deny("wonderland box group unavailable")
	}
	group := floor.BoxGroup
	key := wonderBoxPositionKey(pos)
	if _, ok := group.Opened[key]; ok {
		return nil, Deny("wonderland box already opened")
	}
	used := int64(0)
	for _, r := range group.Opened {
		if r.Player == actor.ID && r.Account == actor.Account {
			used++
		}
	}
	limit := wonderBoxTimes
	if group.Finder == actor.ID && group.Account == actor.Account {
		limit += wonderBoxFinderTimes
	}
	if used >= limit {
		return nil, Deny("wonderland box quota exhausted")
	}
	var current *WonderlandIsland
	var cell *WonderlandLattice
	for i := range floor.Islands {
		if floor.Islands[i].ID == island {
			current = &floor.Islands[i]
			for j := range current.Lattice {
				if current.Lattice[j].Position == pos {
					cell = &current.Lattice[j]
				}
			}
		}
	}
	if cell == nil || cell.Finish != 0 || !wonderBoxWalkable(floor, island, *cell) {
		return nil, Deny("wonderland box event unavailable")
	}
	event := cell.Event.(map[string]any)
	box, ok := event["box"].(map[string]any)
	if !ok || gameconfig.Number(box["userId"]) != 0 {
		return nil, Deny("wonderland box state invalid")
	}
	cfg := e.Config.Get("WonderlandBox", 251002)
	if cfg == nil || cfg.N("activity_type") != 251 || cfg.N("id") != 2 || cfg["reward"] != "170123=1,1" {
		return nil, Deny("wonderland box reward config unavailable")
	}
	award := NewAward()
	if er = e.Grant(actor, award, 170123, 1); er != nil {
		return nil, er
	}
	if group.Opened == nil {
		group.Opened = map[string]WonderlandBoxReceipt{}
	}
	group.Opened[key] = WonderlandBoxReceipt{Player: actor.ID, Account: actor.Account}
	box["userId"] = actor.ID
	box["reward"] = award
	cell.Finish = 1
	event["finishFlag"] = int64(1)
	if er = writePrivate(world, wonderWorldKey, book); er != nil {
		return nil, er
	}
	out, er := e.WonderlandFoundation(world, actor, "getUserData", activity)
	if er != nil {
		return nil, er
	}
	response := map[string]any{"userData": out.(map[string]any)["userData"], "eventData": event, "rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": int64(0)}}
	push := map[string]any{"floorId": floor.ID, "islandId": island, "keyNum": current.Keys, "exploreProgress": current.Progress, "lattices": []WonderlandLattice{*cell}, "opSelf": false}
	return &WonderlandChoiceResult{Response: response, Push: push}, nil
}
