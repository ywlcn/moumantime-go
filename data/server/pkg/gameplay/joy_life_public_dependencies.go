package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) JoyLifeActivityChatScope(actor *storage.Role) (string, error) {
	if !e.JoyLifePublished(actor) {
		return "", Deny("joy life activity chat locked")
	}
	start, _, _ := e.activityPeriod()
	return fmt.Sprintf("\x00chat/joy-life/activity/%d/%d", Get(actor, 1061), start), nil
}

func (e *Engine) JoyLifeRecoverItem(actor *storage.Role) error {
	if !e.JoyLifePublished(actor) {
		return Deny("joy life energy locked")
	}
	start, _, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return err
	}
	if p == nil || p.Period != start {
		return Deny("enter joy life before recovery")
	}
	_, err = e.joyLifeEnergy(actor, p)
	return err
}

func (e *Engine) JoyLifeActivityGroup(world, actor *storage.Role) (any, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life group locked")
	}
	mounts, err := e.joyMountWorld(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for id := range mounts.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows, members := []any{}, []any{}
	seen := map[int64]bool{}
	uid, exp := int64(0), int64(0)
	if u := unions.ForRole(actor.ID); u != nil {
		uid, exp = u.ID, u.Exp
	}
	for _, id := range ids {
		u := unions.ForRole(id)
		if u == nil {
			continue
		}
		members = append(members, map[string]any{"playerId": id, "pos": u.Members[id].Job})
		if !seen[u.ID] {
			seen[u.ID] = true
			rows = append(rows, map[string]any{"unionId": u.ID, "unionName": u.Name, "serverId": Get(actor, 1061)})
		}
	}
	return map[string]any{"groupId": e.GroupID(), "activityCnt": int64(1), "serverList": e.ServerList(), "unionInfoList": rows, "joinMemberList": members, "myUnionId": uid, "unionExp": exp}, nil
}
