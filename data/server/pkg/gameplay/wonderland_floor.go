package gameplay

import (
	"shiguang/pkg/storage"
)

func wonderFloorID(u *WonderlandUser) int64 {
	if u.Floor == 0 {
		return 1
	}
	return u.Floor
}
func wonderMaxFloor(g *WonderlandGroup) int64 {
	if g.MaxFloor == 0 {
		return 1
	}
	return g.MaxFloor
}
func wonderFloorState(g *WonderlandGroup, id int64) *WonderlandFloor {
	if id == 1 {
		return &g.Floor
	}
	return g.Floors[id]
}
func wonderGuardians(g *WonderlandGroup, id int64) map[int64]*WonderlandGuardian {
	if id == 1 {
		if g.Guardians == nil {
			g.Guardians = map[int64]*WonderlandGuardian{}
		}
		return g.Guardians
	}
	if g.GuardianFloors == nil {
		g.GuardianFloors = map[int64]map[int64]*WonderlandGuardian{}
	}
	if g.GuardianFloors[id] == nil {
		g.GuardianFloors[id] = map[int64]*WonderlandGuardian{}
	}
	return g.GuardianFloors[id]
}

func (e *Engine) wonderUnlockNextFloor(g *WonderlandGroup, floor *WonderlandFloor) error {
	if floor.ID != wonderMaxFloor(g) {
		return nil
	}
	for _, island := range floor.Islands {
		if island.Keys <= 0 {
			return nil
		}
	}
	wonderCompleteFloorBox(g, floor)
	if floor.ID >= 99 {
		return nil
	}
	next, _, err := e.wonderFloor(floor.ID + 1)
	if err != nil {
		return err
	}
	if g.Floors == nil {
		g.Floors = map[int64]*WonderlandFloor{}
	}
	if g.Floors[next.ID] != nil {
		return Deny("wonderland next floor duplicate")
	}
	g.Floors[next.ID] = &next
	g.MaxFloor = next.ID
	return nil
}

func (e *Engine) WonderlandEnterFloor(world, actor *storage.Role, activity int64) (any, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return nil, Deny("wonderland not entered")
	}
	if _, err = e.WonderlandFoundation(world, actor, "getUserData", activity); err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	g := book.Groups[u.Group]
	current := wonderFloorID(u)
	if u.LastFloorEnter >= e.Sec() {
		return nil, Deny("wonderland floor transition pending")
	}
	if current < 1 || current >= wonderMaxFloor(g) || current >= 99 {
		return nil, Deny("wonderland next floor locked")
	}
	for _, guard := range wonderGuardians(g, current) {
		if guard != nil && guard.FinderReward != nil && !guard.FinderReward.Claimed && guard.FinderReward.Player == actor.ID && guard.FinderReward.Account == actor.Account {
			return nil, Deny("claim pending wonderland finder rewards before changing floor")
		}
	}
	next := wonderFloorState(g, current+1)
	if next == nil {
		return nil, Deny("wonderland next floor unavailable")
	}
	fresh, pos, err := e.wonderFloor(current + 1)
	if err != nil {
		return nil, err
	}
	if next.ID != fresh.ID || len(next.Islands) != len(fresh.Islands) {
		return nil, Deny("invalid wonderland next floor")
	}
	u.Floor = current + 1
	u.LastFloorEnter = e.Sec()
	u.Island = next.Islands[0].ID
	u.Position = pos
	if err = writePrivate(actor, wonderUserKey, u); err != nil {
		return nil, err
	}
	b, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
	if err != nil {
		return nil, err
	}
	if b != nil && b.Entered {
		b.Entered = false
		if err = writePrivate(actor, wonderBattleKey, b); err != nil {
			return nil, err
		}
	}
	return e.WonderlandFoundation(world, actor, "getUserData", activity)
}
