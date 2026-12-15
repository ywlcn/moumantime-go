package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func mobeiRosterOperation(op string) bool {
	return op == "getGroupInfo" || op == "getUnionList" || op == "getMemberList" || op == "unionBossScore"
}

// Current-day frozen qualification only. Removing an invalid guild also removes
// its paired opponent from this view; no replacement pair or score is invented.
func (e *Engine) mobeiRoster(shared *storage.Role, registry *UnionRegistry, d *MobeiDay, roles map[string]*storage.Role, mine, server, day int64, op string, target int64) (any, error) {
	valid := map[int64]*MobeiUnion{}
	if d != nil && d.Day == day && d.Server == server {
		for id, u := range d.Unions {
			if u == nil || u.ID != id || u.Group <= 0 {
				continue
			}
			enemy := d.Unions[u.Enemy]
			if enemy == nil || enemy.Enemy != id || enemy.Group != u.Group {
				continue
			}
			if mobeiGuild(registry.Guilds[id], server, roles) && mobeiGuild(registry.Guilds[u.Enemy], server, roles) {
				valid[id] = u
			}
		}
	}
	ordered := []*MobeiUnion{}
	for _, u := range valid {
		ordered = append(ordered, u)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Damage == ordered[j].Damage {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].Damage > ordered[j].Damage
	})
	if op == "getMemberList" {
		frozen := valid[target]
		if frozen == nil {
			return nil, Deny("mobei participating union unavailable")
		}
		g := registry.Guilds[target]
		members := []map[string]any{}
		for id, old := range frozen.Members {
			m := g.Members[id]
			if _, ok := mobeiMember(g, id, day, server, roles); ok && m.Account == old.Account && m.Joined == old.Joined {
				members = append(members, map[string]any{"roleId": id, "position": m.Job})
			}
		}
		sort.Slice(members, func(i, j int) bool {
			a, b := members[i], members[j]
			if a["position"].(int64) == b["position"].(int64) {
				return a["roleId"].(int64) < b["roleId"].(int64)
			}
			return a["position"].(int64) < b["position"].(int64)
		})
		return map[string]any{"joinMemberInfoList": members, "unionLv": g.Level}, nil
	}
	if op == "getUnionList" {
		list := []any{}
		for _, u := range ordered {
			g := registry.Guilds[u.ID]
			list = append(list, map[string]any{"unionId": u.ID, "name": g.Name, "serverId": server})
		}
		return map[string]any{"unionList": list}, nil
	}
	groups := []MobeiGroup{}
	seen := map[int64]bool{}
	for _, u := range ordered {
		if !seen[u.Group] {
			seen[u.Group] = true
			groups = append(groups, MobeiGroup{1, u.Group})
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].GroupID < groups[j].GroupID })
	if op == "unionBossScore" {
		if d == nil {
			return nil, Deny("mobei qualification not frozen for current day")
		}
		infos := []any{}
		for _, group := range groups {
			unions := []any{}
			for _, u := range ordered {
				if u.Group == group.GroupID {
					g := registry.Guilds[u.ID]
					unions = append(unions, map[string]any{"unionId": u.ID, "serverId": server, "flag": g.Flag, "score": u.Damage})
				}
			}
			infos = append(infos, map[string]any{"groupInfo": group, "unionInfos": unions})
		}
		return map[string]any{"infoList": infos}, nil
	}
	if target > 0 && !seen[target] {
		return nil, Deny("mobei group not found")
	}
	if target == 0 {
		if own := valid[mine]; own != nil {
			target = own.Group
		} else if len(groups) > 0 {
			target = groups[0].GroupID
		}
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return nil, err
	}
	rows := []any{}
	myRank, myScore := int64(0), int64(0)
	for i, u := range ordered {
		rank := int64(i + 1)
		if u.ID == mine {
			myRank, myScore = rank, u.Damage
		}
		if u.Group != target {
			continue
		}
		g := registry.Guilds[u.ID]
		leader := roles[g.Members[g.Leader].Account]
		name, _ := leader.Attributes["7001"].(string)
		counts := map[int64]int64{}
		if m := metadata[u.ID]; m != nil {
			for _, t := range m.Trophies {
				counts[t.TrophyTid]++
			}
		}
		tids := []int64{}
		for tid := range counts {
			tids = append(tids, tid)
		}
		sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
		trophies := []any{}
		for _, tid := range tids {
			trophies = append(trophies, map[string]any{"tid": tid, "count": counts[tid]})
		}
		power := int64(0)
		for id, old := range u.Members {
			m := g.Members[id]
			if r, ok := mobeiMember(g, id, day, server, roles); ok && m.Account == old.Account && m.Joined == old.Joined {
				p := max(int64(0), Get(r, 62099))
				if p > 9007199254740991-power {
					return nil, Deny("mobei union power out of range")
				}
				power += p
			}
		}
		rows = append(rows, map[string]any{"baseData": map[string]any{"unionId": u.ID, "serverId": server, "flag": g.Flag, "trophies": trophies, "medalType": []any{}}, "masterId": g.Leader, "masterName": name, "rank": rank, "score": u.Damage, "fightValue": power})
	}
	return map[string]any{"groupList": groups, "dataList": rows, "myRank": myRank, "myScore": myScore}, nil
}
