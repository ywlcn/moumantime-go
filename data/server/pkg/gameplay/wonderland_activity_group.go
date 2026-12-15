package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// The current local boat is the group; only real participating current members appear.
func (e *Engine) WonderlandActivityGroup(world, actor *storage.Role, activity int64) (any, error) {
	if activity != 819 || Get(actor, 1061) <= 0 {
		return nil, Deny("invalid wonderland group request")
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	p, end, show := e.activityPeriod()
	if (u == nil || u.Period != p) && e.Sec() < end {
		if Get(actor, Key(2004, 6160)) == 0 || actor.ID <= 0 || actor.Account == "" {
			return nil, Deny("wonderland preview unavailable")
		}
		unions, er := e.wonderlandUnions(world)
		if er != nil {
			return nil, er
		}
		guild := unions.ForRole(actor.ID)
		group, uid, exp := actor.ID, int64(0), int64(0)
		rows, members := []any{}, []any{}
		if guild != nil {
			if guild.ID <= 0 || guild.Members[actor.ID].Account != actor.Account {
				return nil, Deny("wonderland preview membership mismatch")
			}
			group, uid, exp = guild.ID, guild.ID, guild.Exp
			rows = append(rows, map[string]any{"unionId": guild.ID, "unionName": guild.Name, "serverId": Get(actor, 1061)})
		}
		// A pending local boat identity is derived from the real union/role. No
		// participant, world group, asset, or cross-server assignment is created.
		return map[string]any{"groupId": group, "activityCnt": int64(1), "serverList": []int64{Get(actor, 1061)}, "unionInfoList": rows, "joinMemberList": members, "myUnionId": uid, "unionExp": exp}, nil
	}
	if u == nil || u.Period != p || Get(actor, Key(2004, 6160)) == 0 || e.Sec() < p+86400 || e.Sec() >= show {
		return nil, Deny("wonderland group unavailable")
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != p || book.Groups[u.Group] == nil || book.Groups[u.Group].Members[actor.ID] != actor.Account {
		return nil, Deny("wonderland participant identity mismatch")
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	accounts := map[string]int64{}
	if u.Union == 0 {
		if guild != nil || u.Group != fmt.Sprintf("p:%d", actor.ID) {
			return nil, Deny("wonderland membership changed")
		}
		accounts[actor.Account] = actor.ID
	} else {
		if guild == nil || guild.ID != u.Union || guild.Members[actor.ID].Account != actor.Account {
			return nil, Deny("wonderland membership changed")
		}
		for id, account := range book.Groups[u.Group].Members {
			if m, ok := guild.Members[id]; ok && m.Account == account {
				if id <= 0 || account == "" || account == world.Account || len(accounts) >= 4096 {
					return nil, Deny("invalid wonderland members")
				}
				accounts[account] = id
			}
		}
	}
	group, uid, exp := actor.ID, int64(0), int64(0)
	rows, members := []any{}, []any{}
	if guild != nil {
		group, uid, exp = guild.ID, guild.ID, guild.Exp
		rows = append(rows, map[string]any{"unionId": guild.ID, "unionName": guild.Name, "serverId": Get(actor, 1061)})
	}
	ids := []int64{}
	for _, id := range accounts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		pos := int64(0)
		if guild != nil {
			pos = guild.Members[id].Job
		}
		members = append(members, map[string]any{"playerId": id, "pos": pos})
	}
	return map[string]any{"groupId": group, "activityCnt": int64(1), "serverList": []int64{Get(actor, 1061)}, "unionInfoList": rows, "joinMemberList": members, "myUnionId": uid, "unionExp": exp}, nil
}
