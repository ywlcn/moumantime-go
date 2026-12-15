package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type WonderlandLattice struct {
	Position WonderlandPosition `json:"position" msgpack:"position"`
	Finish   int64              `json:"finishFlag" msgpack:"finishFlag"`
	Event    any                `json:"event" msgpack:"event"`
}

// Local deterministic exploration spends one energy to discover an authored
// EVENT tile. Guardian, choice and lamp events defer their own completion.
func (e *Engine) WonderlandExplore(world, actor *storage.Role, activity int64, pos WonderlandPosition) (any, map[string]int64, any, error) {
	return e.wonderlandExplore(world, actor, activity, pos, false)
}

func (e *Engine) wonderlandExplore(world, actor *storage.Role, activity int64, pos WonderlandPosition, light bool) (any, map[string]int64, any, error) {
	return e.wonderlandExploreMode(world, actor, activity, pos, light, false)
}
func (e *Engine) wonderlandExploreMode(world, actor *storage.Role, activity int64, pos WonderlandPosition, light, batch bool) (any, map[string]int64, any, error) {
	if _, err := e.WonderlandIslandList(world, actor, activity); err != nil {
		return nil, nil, nil, err
	}
	deny := func(s string) (any, map[string]int64, any, error) { return nil, nil, nil, Deny(s) }
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return deny("wonderland not entered")
	}
	out, err := e.WonderlandFoundation(world, actor, "getUserData", activity)
	if err != nil {
		return nil, nil, nil, err
	}
	dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if pos.X < 0 || pos.Y < 0 || pos.X > 256 || pos.Y > 256 || (!light && !batch && dx+dy != 1) {
		return deny("wonderland explore must be adjacent")
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, nil, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil {
		return deny("wonderland player floor unavailable")
	}
	guardians := wonderGuardians(g, floor.ID)
	var island *WonderlandIsland
	for i := range floor.Islands {
		if floor.Islands[i].ID == u.Island {
			island = &floor.Islands[i]
		}
	}
	if island == nil {
		return deny("wonderland island unavailable")
	}
	for _, cell := range island.Lattice {
		if cell.Position == pos {
			return deny("wonderland tile already discovered")
		}
	}
	mapID := int64(0)
	for _, r := range e.Config.Tables["WonderlandMap"] {
		if r.N("activity_type") == 251 && r.N("id") == floor.ID {
			mapID = r.N("map")
		}
	}
	terrain, total := int64(-1), int64(0)
	for _, r := range e.Config.Tables["WonderlandIsland"] {
		if r.N("activity_type") != 251 || r.N("mapId") != mapID || r.N("id") != u.Island {
			continue
		}
		raw, _ := r["mapParam"].(string)
		for _, v := range strings.Split(raw, "|") {
			bits := strings.Split(v, "=")
			if len(bits) != 2 {
				return deny("invalid wonderland terrain")
			}
			xy := strings.Split(bits[0], ",")
			if len(xy) != 2 {
				return deny("invalid wonderland terrain")
			}
			x, a := strconv.ParseInt(xy[0], 10, 64)
			y, b := strconv.ParseInt(xy[1], 10, 64)
			k, c := strconv.ParseInt(bits[1], 10, 64)
			if a != nil || b != nil || c != nil {
				return deny("invalid wonderland terrain")
			}
			if k == 3 {
				total++
			}
			if (WonderlandPosition{x, y}) == pos {
				terrain = k
			}
		}
	}
	if terrain != 3 || total <= 0 || len(island.Lattice) >= 4096 {
		return deny("wonderland tile not explorable")
	}
	if err = e.WonderlandRecoverItem(actor); err != nil {
		return nil, nil, nil, err
	}
	if !light {
		if err = Spend(actor, 170120, 1); err != nil {
			return nil, nil, nil, err
		}
	}
	spawn := guardians[u.Island] == nil && len(island.Lattice) >= 2 && island.Keys == 0
	var guard *WonderlandGuardian
	if spawn {
		power, _ := out.(map[string]any)["userData"].(map[string]any)["power"].(int64)
		if power <= 0 || power > (9007199254740991-1)/2 {
			return deny("wonderland guardian power invalid")
		}
		mapType := int64(0)
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") == 251 && r.N("mapId") == mapID && r.N("id") == u.Island {
				mapType = r.N("mapType")
			}
		}
		if mapType < 1 || mapType > 3 {
			return deny("wonderland guardian type unavailable")
		}
		guard = &WonderlandGuardian{Position: pos, Island: u.Island, Monster: 5 + mapType, Finder: actor.ID, Created: e.Sec(), HP: power*2 + 1}
		if guardians == nil {
			guardians = map[int64]*WonderlandGuardian{}
		}
		guardians[u.Island] = guard
	}
	choose := !spawn && len(island.Lattice)%4 == 3
	choice := int64(0)
	if choose {
		choice = e.wonderChooseID(floor.ID, u.Island)
		if choice == 0 {
			return deny("wonderland choice config unavailable")
		}
	}
	lamp := !light && !spawn && !choose && len(island.Lattice)%8 == 5
	relic := !light && !spawn && !choose && !lamp && len(island.Lattice) >= 12 && len(island.Lattice)%12 == 0
	var pvp any
	if !light && !spawn && !choose && !lamp && !relic && len(island.Lattice)%8 == 6 {
		pvp, err = e.wonderPvpEvent(world, book, g, actor, u, pos)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	var boxCells []WonderlandLattice
	if !light && !spawn && !choose && !lamp && !relic && pvp == nil && len(island.Lattice) >= 8 {
		boxCells, err = e.wonderGenerateBoxes(floor, island, actor, pos, mapID)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	award := NewAward()
	if !spawn && !choose && !lamp && !relic && pvp == nil && len(boxCells) == 0 {
		if err = e.Grant(actor, award, 101000, 1); err != nil {
			return nil, nil, nil, err
		}
	}
	cell := WonderlandLattice{Position: pos, Finish: 1, Event: map[string]any{"eventId": int64(10), "userId": actor.ID, "findUser": actor.ID, "isLandId": u.Island, "position": []WonderlandPosition{pos}, "finishFlag": int64(1)}}
	if spawn {
		cell.Finish = 0
		cell.Event = guard.event()
	}
	if choose {
		cell.Finish = 0
		cell.Event = map[string]any{"eventId": int64(4), "chooseConfigId": choice, "userId": actor.ID, "findUser": actor.ID, "isLandId": u.Island, "position": []WonderlandPosition{pos}, "finishFlag": int64(0)}
	}
	if lamp {
		cell.Finish = 0
		cell.Event = map[string]any{"eventId": int64(7), "userId": actor.ID, "findUser": actor.ID, "isLandId": u.Island, "position": []WonderlandPosition{pos}, "finishFlag": int64(0)}
	}
	if relic {
		cell.Finish = 0
		cell.Event = wonderRelicEvent(actor, u.Island, pos)
	}
	if pvp != nil {
		cell.Finish = 0
		cell.Event = pvp
	}
	lattices := []WonderlandLattice{cell}
	if len(boxCells) > 0 {
		lattices = boxCells
	}
	island.Lattice = append(island.Lattice, lattices...)
	island.Progress = int64(len(island.Lattice)) * 1000 / total
	u.Explored = wonderExplorationScores(g)[actor.ID]
	fund, er := e.activityProgress(actor, 819)
	if er != nil {
		return nil, nil, nil, er
	}
	for _, c := range wonderlandFundDefinition().Conditions {
		fund.Progress[c.ID] = u.Explored
	}
	if er = saveActivityProgress(actor, 819, fund); er != nil {
		return nil, nil, nil, er
	}
	if err = writePrivate(actor, wonderUserKey, u); err != nil {
		return nil, nil, nil, err
	}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, nil, nil, err
	}
	recipients := map[string]int64{}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, nil, nil, err
	}
	for id, account := range g.Members {
		memberFloor := g.MemberFloors[id]
		if memberFloor == 0 {
			memberFloor = 1
		}
		if memberFloor != floor.ID {
			continue
		}
		if account == actor.Account {
			recipients[account] = id
			continue
		}
		for _, guild := range unions.Guilds {
			if guild != nil && guild.ID == g.Union {
				if m, ok := guild.Members[id]; ok && m.Account == account {
					recipients[account] = id
				}
			}
		}
	}
	maxProgress, err := e.wonderMaxFloorProgress(g)
	if err != nil {
		return nil, nil, nil, err
	}
	out.(map[string]any)["userData"].(map[string]any)["unionData"].(map[string]any)["maxFloorExploreProgress"] = maxProgress
	out.(map[string]any)["userData"].(map[string]any)["score"] = wonderExplorationScores(g)[actor.ID]
	push := map[string]any{"floorId": floor.ID, "islandId": u.Island, "keyNum": island.Keys, "exploreProgress": island.Progress, "lattices": lattices, "opSelf": false}
	return map[string]any{"userData": out.(map[string]any)["userData"], "exploreResult": map[string]any{"lattices": lattices, "rewardData": map[string]any{"reward": award, "score": int64(len(lattices)), "keyNum": int64(0)}}}, recipients, push, nil
}
