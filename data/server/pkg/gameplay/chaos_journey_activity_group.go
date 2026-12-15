package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// The common cycle widget reads the same frozen weekly roster as city combat.
// Current membership is intersected with that snapshot, never invented.
func (e *Engine) ChaosJourneyActivityGroup(world, actor *storage.Role, activity int64) (any, error) {
	info, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	v := info.(map[string]any)
	group := v["groupId"].(int64)
	uid := v["myUnionId"].(int64)
	ids := []int64{}
	for id, g := range book.Guilds {
		if group > 0 && g != nil && g.Group == group {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows, members := []any{}, []any{}
	var exp int64
	for _, id := range ids {
		g := unions.Guilds[id]
		if g == nil {
			continue
		}
		old := book.Guilds[id]
		people := []int64{}
		for rid, account := range old.Members {
			if m, ok := g.Members[rid]; ok && m.Account == account {
				people = append(people, rid)
			}
		}
		sort.Slice(people, func(i, j int) bool { return people[i] < people[j] })
		if len(people) == 0 {
			continue
		}
		rows = append(rows, map[string]any{"unionId": id, "unionName": g.Name, "serverId": Get(actor, 1061)})
		for _, rid := range people {
			members = append(members, map[string]any{"playerId": rid, "pos": g.Members[rid].Job})
		}
		if id == uid {
			exp = g.Exp
		}
	}
	return map[string]any{"groupId": group, "activityCnt": int64(1), "serverList": []int64{Get(actor, 1061)}, "unionInfoList": rows, "joinMemberList": members, "myUnionId": uid, "unionExp": exp}, nil
}
