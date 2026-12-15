package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) SixCampActivityGroup(shared, actor *storage.Role) (any, error) {
	if _, err := e.SixCampDetail(actor, SixCampActivityID); err != nil {
		return nil, err
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	unions := []any{}
	members := []any{}
	var unionID, group, exp int64
	if guild := u.ForRole(actor.ID); guild != nil {
		unionID = guild.ID
		exp = guild.Exp
		group = v.Unions[unionID].Group
		ids := []int64{}
		for id, r := range v.Unions {
			if r.Group == group {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			g := u.Guilds[id]
			if g == nil || len(g.Members) == 0 {
				continue
			}
			unions = append(unions, map[string]any{"unionId": id, "unionName": g.Name, "serverId": Get(actor, 1061)})
			pids := []int64{}
			for id := range g.Members {
				pids = append(pids, id)
			}
			sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
			for _, pid := range pids {
				members = append(members, map[string]any{"playerId": pid, "pos": g.Members[pid].Job})
			}
		}
	}
	servers := []int64{}
	if Get(actor, 1061) > 0 {
		servers = append(servers, Get(actor, 1061))
	}
	out := map[string]any{"unionInfoList": unions, "joinMemberList": members, "myUnionId": unionID, "unionExp": exp, "groupId": group, "serverList": servers}
	return out, writePrivate(shared, "six-camp:world", v)
}
