package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Group information uses the same frozen weekly roster as entry and combat.
func (e *Engine) YanFireActivityGroup(shared, actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire locked")
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	live, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	guild := roster.member(actor)
	unionID, group, exp := int64(0), int64(0), int64(0)
	unions, members := []any{}, []any{}
	own, other := []int64{}, []int64{}
	if guild != nil {
		unionID = guild.ID
		group = e.GroupID()
		if g := live.Guilds[unionID]; g != nil {
			exp = g.Exp
		}
		ids := []int64{}
		for id := range roster.Unions {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			g := roster.Unions[id]
			name := ""
			if current := live.Guilds[id]; current != nil {
				name = current.Name
			}
			unions = append(unions, map[string]any{"unionId": id, "unionName": name, "serverId": Get(actor, 1061), "campId": g.Camp})
			players := []int64{}
			for id := range g.Members {
				players = append(players, id)
			}
			sort.Slice(players, func(i, j int) bool { return players[i] < players[j] })
			for _, id := range players {
				members = append(members, map[string]any{"playerId": id, "pos": g.Members[id].Job})
			}
			if guild.Camp > 0 && g.Camp == guild.Camp {
				own = append(own, id)
			} else {
				other = append(other, id)
			}
		}
	}
	servers := e.ServerList()
	out := map[string]any{"unionInfoList": unions, "joinMemberList": members, "myUnionId": unionID, "unionExp": exp, "groupId": group, "activityCnt": int64(1), "serverList": servers, "myCampUnionList": own, "otherCampUnionList": other}
	return out, writePrivate(shared, yanFireKey, roster)
}
