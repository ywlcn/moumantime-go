package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// A local floor chest is created once at actual floor completion. Eligibility
// is frozen then; later entrants cannot acquire retroactive rewards.
type WonderlandFloorBox struct {
	Eligible map[int64]string
	Received map[int64]*Award
}

func wonderCompleteFloorBox(g *WonderlandGroup, floor *WonderlandFloor) {
	if g.FloorBoxes == nil {
		g.FloorBoxes = map[int64]*WonderlandFloorBox{}
	}
	if g.FloorBoxes[floor.ID] != nil {
		return
	}
	eligible := map[int64]string{}
	for id, account := range g.Members {
		f := g.MemberFloors[id]
		if f == 0 {
			f = 1
		}
		if f == floor.ID {
			eligible[id] = account
		}
	}
	g.FloorBoxes[floor.ID] = &WonderlandFloorBox{Eligible: eligible, Received: map[int64]*Award{}}
}

func (e *Engine) WonderlandFloorBox(world, actor *storage.Role, op string, activity, floorID int64) (any, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return nil, Deny("wonderland not entered")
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
	if op == "floorBoxReceive" {
		box := g.FloorBoxes[floorID]
		if box == nil || box.Eligible[actor.ID] != actor.Account || box.Received[actor.ID] != nil {
			return nil, Deny("wonderland floor box unavailable")
		}
		if box.Received == nil {
			box.Received = map[int64]*Award{}
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, 1); err != nil {
			return nil, err
		}
		box.Received[actor.ID] = award
		if err = writePrivate(world, wonderWorldKey, book); err != nil {
			return nil, err
		}
		return map[string]any{"userData": out.(map[string]any)["userData"], "rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": int64(0)}}, nil
	}
	if op != "floorBoxList" {
		return nil, Deny("unsupported wonderland floor box operation")
	}
	ids := []int64{}
	for id := range g.FloorBoxes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows := []any{}
	for _, id := range ids {
		box := g.FloorBoxes[id]
		if box == nil {
			continue
		}
		mine, received := int64(0), int64(0)
		if box.Eligible[actor.ID] == actor.Account {
			mine = 1
		}
		if box.Received[actor.ID] != nil {
			received = 1
		}
		members := []int64{}
		for uid := range box.Received {
			members = append(members, uid)
		}
		sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
		records := []any{}
		for _, uid := range members {
			records = append(records, map[string]any{"userId": uid, "awardData": box.Received[uid]})
		}
		rows = append(rows, map[string]any{"floorId": id, "allNum": int64(len(box.Eligible)), "residueNum": int64(len(box.Eligible) - len(box.Received)), "myAllNum": mine, "myReceivedNum": received, "receiveData": records})
	}
	return map[string]any{"floorBoxData": rows}, nil
}
