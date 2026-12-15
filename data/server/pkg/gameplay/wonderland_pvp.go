package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Encounters use actual enrolled opponents' latest published boat-scaled power.
// They are local sparring snapshots, with no debit or defeat applied to opponents.
func (e *Engine) wonderPvpEvent(world *storage.Role, book *WonderlandWorld, own *WonderlandGroup, actor *storage.Role, u *WonderlandUser, pos WonderlandPosition) (any, error) {
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	for key, g := range book.Groups {
		if g != nil && g.Union > 0 && g.Union != own.Union && g.Server == own.Server {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := book.Groups[key]
		ids := []int64{}
		for id, account := range g.Members {
			guild := unions.ForRole(id)
			if guild != nil && guild.ID == g.Union && guild.Members[id].Account == account && g.MemberFloors[id] == wonderFloorID(u) && g.PvpPowers[id] > 0 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) == 0 {
			continue
		}
		if len(ids) > 5 {
			ids = ids[:5]
		}
		rows := []any{}
		for _, id := range ids {
			rows = append(rows, map[string]any{"userId": id, "power": g.PvpPowers[id], "unionData": map[string]any{"boatLevel": g.Level}})
		}
		return map[string]any{"eventId": 3, "userId": actor.ID, "findUser": actor.ID, "isLandId": u.Island, "position": []WonderlandPosition{pos}, "finishFlag": 0, "unionBattle": map[string]any{"unionId": g.Union, "targetUserData": rows}}, nil
	}
	return nil, nil
}

// One energy buys one attempt. Current power is a sequential budget against
// frozen real opponent power; each defeated opponent grants one copper.
func (e *Engine) WonderlandPvp(world, actor *storage.Role, activity, island int64, pos WonderlandPosition) (any, map[string]int64, any, error) {
	deny := func(s string) (any, map[string]int64, any, error) { return nil, nil, nil, Deny(s) }
	if activity != 819 {
		return deny("invalid wonderland pvp activity")
	}
	recipients, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, nil, err
	}
	if u.Island != island {
		return deny("foreign wonderland pvp island")
	}
	dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy > 1 {
		return deny("wonderland pvp out of reach")
	}
	out, err := e.WonderlandFoundation(world, actor, "getUserData", activity)
	if err != nil {
		return nil, nil, nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, nil, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil {
		return deny("wonderland pvp floor unavailable")
	}
	var cell *WonderlandLattice
	for i := range floor.Islands {
		if floor.Islands[i].ID == island {
			for j := range floor.Islands[i].Lattice {
				c := &floor.Islands[i].Lattice[j]
				if c.Position == pos {
					cell = c
				}
			}
		}
	}
	if cell == nil || cell.Finish != 0 {
		return deny("wonderland pvp absent or finished")
	}
	event, ok := cell.Event.(map[string]any)
	if !ok || gameconfig.Number(event["eventId"]) != 3 || gameconfig.Number(event["findUser"]) != actor.ID {
		return deny("wonderland pvp not owned")
	}
	battle, ok := event["unionBattle"].(map[string]any)
	if !ok {
		return deny("invalid wonderland opponent snapshot")
	}
	targets, ok := battle["targetUserData"].([]any)
	if !ok || len(targets) < 1 || len(targets) > 5 {
		return deny("invalid wonderland opponents")
	}
	data := out.(map[string]any)["userData"].(map[string]any)
	budget := gameconfig.Number(data["power"])
	wins := int64(0)
	seen := map[int64]bool{}
	for _, v := range targets {
		row, ok := v.(map[string]any)
		if !ok {
			return deny("invalid wonderland opponent")
		}
		id, power := gameconfig.Number(row["userId"]), gameconfig.Number(row["power"])
		if id <= 0 || seen[id] || power <= 0 || power > 9007199254740991 {
			return deny("invalid wonderland opponent power")
		}
		seen[id] = true
		if wins == int64(len(seen)-1) && budget >= power {
			budget -= power
			wins++
		}
	}
	if err = e.WonderlandRecoverItem(actor); err != nil {
		return nil, nil, nil, err
	}
	if err = Spend(actor, 170120, 1); err != nil {
		return nil, nil, nil, err
	}
	award := NewAward()
	if wins > 0 {
		if err = e.Grant(actor, award, 101000, wins); err != nil {
			return nil, nil, nil, err
		}
	}
	cell.Finish = 1
	event["finishFlag"] = 1
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, nil, nil, err
	}
	data["energy"] = Get(actor, Key(13005, 170120))
	reward := map[string]any{"reward": award, "score": 0, "keyNum": 0}
	reply := map[string]any{"userData": data, "battleResult": map[string]any{"eventData": event, "rewardData": reward, "winFlag": wins == int64(len(targets)), "winNum": wins}}
	for account, id := range recipients {
		f := g.MemberFloors[id]
		if f == 0 {
			f = 1
		}
		if f != floor.ID {
			delete(recipients, account)
		}
	}
	return reply, recipients, map[string]any{"floorId": floor.ID, "islandId": island, "lattices": []WonderlandLattice{*cell}, "opSelf": false}, nil
}
