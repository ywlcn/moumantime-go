package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func wonderRelicEvent(actor *storage.Role, island int64, pos WonderlandPosition) map[string]any {
	rewards := []any{}
	for i, n := range []int64{1, 2, 5} {
		rewards = append(rewards, map[string]any{"index": i, "receiveFlag": 0, "reward": fmt.Sprintf("101000=%d", n)})
	}
	return map[string]any{"eventId": 8, "userId": actor.ID, "findUser": actor.ID, "isLandId": island, "position": []WonderlandPosition{pos}, "finishFlag": 0, "effectBuffIds": []int64{}, "receivedRelicReward": rewards}
}

// Local relic: three actual copper rewards (1,2,5), successive energy costs
// 1,2,3. The owner may abandon; no reward is ever granted by reveal/query.
func (e *Engine) WonderlandRelic(world, actor *storage.Role, activity, island, index int64, pos WonderlandPosition) (any, map[string]int64, any, error) {
	deny := func(s string) (any, map[string]int64, any, error) { return nil, nil, nil, Deny(s) }
	if activity != 819 || index < -1 || index > 2 {
		return deny("invalid wonderland relic request")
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
		return deny("foreign wonderland relic island")
	}
	dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy > 1 {
		return deny("wonderland relic out of reach")
	}
	out, err := e.WonderlandFoundation(world, actor, "getUserData", 819)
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
		return deny("wonderland relic floor unavailable")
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
		return deny("wonderland relic absent or finished")
	}
	event, ok := cell.Event.(map[string]any)
	if !ok || gameconfig.Number(event["eventId"]) != 8 || gameconfig.Number(event["findUser"]) != actor.ID {
		return deny("wonderland relic not owned")
	}
	rewards, ok := event["receivedRelicReward"].([]any)
	if !ok || len(rewards) != 3 {
		return deny("invalid wonderland relic state")
	}
	got := int64(0)
	for _, x := range rewards {
		row, ok := x.(map[string]any)
		if !ok {
			return deny("invalid wonderland relic reward")
		}
		v := gameconfig.Number(row["receiveFlag"])
		if v < 0 || v > 1 {
			return deny("invalid wonderland relic flag")
		}
		got += v
	}
	award := NewAward()
	if index < 0 {
		cell.Finish = 1
		event["finishFlag"] = 1
	} else {
		row := rewards[index].(map[string]any)
		if gameconfig.Number(row["receiveFlag"]) != 0 {
			return deny("wonderland relic already received")
		}
		if err = e.WonderlandRecoverItem(actor); err != nil {
			return nil, nil, nil, err
		}
		if err = Spend(actor, 170120, got+1); err != nil {
			return nil, nil, nil, err
		}
		if err = e.Grant(actor, award, 101000, []int64{1, 2, 5}[index]); err != nil {
			return nil, nil, nil, err
		}
		row["receiveFlag"] = 1
		if got == 2 {
			cell.Finish = 1
			event["finishFlag"] = 1
		}
	}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, nil, nil, err
	}
	data := out.(map[string]any)["userData"].(map[string]any)
	data["energy"] = Get(actor, Key(13005, 170120))
	reply := map[string]any{"userData": data, "eventData": event, "rewardData": map[string]any{"reward": award, "score": 0, "keyNum": 0}}
	push := map[string]any{"floorId": floor.ID, "islandId": island, "lattices": []WonderlandLattice{*cell}, "opSelf": false}
	for account, id := range recipients {
		memberFloor := g.MemberFloors[id]
		if memberFloor == 0 {
			memberFloor = 1
		}
		if memberFloor != floor.ID {
			delete(recipients, account)
		}
	}
	return reply, recipients, push, nil
}
func wonderRelicConfigs() []any {
	rows := []any{}
	for i, n := range []int64{1, 2, 5} {
		rows = append(rows, map[string]any{"id": i + 1, "reward": fmt.Sprintf("101000=%d,1", n)})
	}
	return rows
}
