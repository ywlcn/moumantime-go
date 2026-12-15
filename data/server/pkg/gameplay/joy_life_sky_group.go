package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) JoyLifeSkyActivityGroup(world, actor *storage.Role) (any, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life group locked")
	}
	mounts, err := e.joyCivilMountWorld(world, Get(actor, 1061), 817)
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
