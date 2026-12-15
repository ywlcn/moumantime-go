package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

func (e *Engine) wonderChooseID(floor, island int64) int64 {
	ids := []int64{}
	for _, r := range e.Config.Tables["WonderlandChoose"] {
		if r.N("activity_type") == 251 && e.Config.Get("ChooseEvent", r.N("id")) != nil {
			ids = append(ids, r.N("id"))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return 0
	}
	return ids[(floor+island-2)%int64(len(ids))]
}

type WonderlandChoiceResult struct{ Response, Push any }

func (e *Engine) WonderlandChoose(world, actor *storage.Role, activity, island, index int64, pos WonderlandPosition) (*WonderlandChoiceResult, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period || u.Island != island {
		return nil, Deny("wonderland choice unavailable")
	}
	dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy > 1 {
		return nil, Deny("wonderland choice must be adjacent")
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
	var cell *WonderlandLattice
	var current *WonderlandIsland
	for n := range floor.Islands {
		if floor.Islands[n].ID == island {
			current = &floor.Islands[n]
			for j := range floor.Islands[n].Lattice {
				c := &floor.Islands[n].Lattice[j]
				if c.Position == pos {
					cell = c
				}
			}
		}
	}
	if cell == nil || cell.Finish != 0 {
		return nil, Deny("wonderland choice already finished or missing")
	}
	event, ok := cell.Event.(map[string]any)
	if !ok || gameconfig.Number(event["eventId"]) != 4 || gameconfig.Number(event["findUser"]) != actor.ID {
		return nil, Deny("wonderland choice not owned")
	}
	choice := gameconfig.Number(event["chooseConfigId"])
	var kinds []string
	for _, r := range e.Config.Tables["WonderlandChoose"] {
		if r.N("activity_type") == 251 && r.N("id") == choice {
			raw, _ := r["type"].(string)
			kinds = strings.Split(raw, "|")
		}
	}
	cfg := e.Config.Get("ChooseEvent", choice)
	if cfg == nil || index < 0 || index >= int64(len(kinds)) || len(cfg.A("options")) != len(kinds) {
		return nil, Deny("invalid wonderland choice index")
	}
	correct := kinds[index] == "1"
	award := NewAward()
	if correct {
		if err = e.Grant(actor, award, 101000, 1); err != nil {
			return nil, err
		}
	}
	cell.Finish = 1
	event["finishFlag"] = int64(1)
	event["chooseIndex"] = index
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, err
	}
	response := map[string]any{"userData": out.(map[string]any)["userData"], "chooseTrue": correct, "chooseConfigId": choice, "eventData": event, "rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": int64(0)}}
	push := map[string]any{"floorId": floor.ID, "islandId": island, "keyNum": current.Keys, "exploreProgress": current.Progress, "lattices": []WonderlandLattice{*cell}, "opSelf": false}
	return &WonderlandChoiceResult{Response: response, Push: push}, nil
}
