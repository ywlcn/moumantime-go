package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const UnionAreaWarActivityID int64 = 820
const unionAreaWarCutoff int64 = 112 // Local 16 groups of seven; not recovered live configuration.
type UnionAreaWarEntry struct {
	Union, Flag, Power, ServerID int64
	Name                         string
	Members                      map[int64]string
}
type UnionAreaWarWorld struct {
	Period, Frozen, ServerID int64
	Entries                  []UnionAreaWarEntry
}

func UnionAreaWarAccounts(shared *storage.Role) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, g := range u.Guilds {
		for _, m := range g.Members {
			if m.Account != "" {
				set[m.Account] = true
			}
		}
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}
func (e *Engine) unionAreaWarWorld(shared *storage.Role, players map[string]*storage.Role, serverID int64) (*UnionAreaWarWorld, error) {
	start, _, _ := e.activityPeriod()
	key := fmt.Sprintf("union-area-war:world:%d", serverID)
	v, err := readPrivate[*UnionAreaWarWorld](shared, key)
	if err != nil {
		return nil, err
	}
	if v != nil && v.Period == start && v.Frozen > 0 {
		return v, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	v = &UnionAreaWarWorld{Period: start, ServerID: serverID, Entries: []UnionAreaWarEntry{}}
	for _, g := range u.Guilds {
		if e.Sec() >= start+24*3600 && g.Created > start+24*3600 {
			continue
		}
		leaderMember, ok := g.Members[g.Leader]
		if !ok || leaderMember.Account == "" {
			continue
		}
		leader := players[leaderMember.Account]
		if leader == nil || leader.ID != g.Leader || leader.Account != leaderMember.Account {
			return nil, ErrUnionParticipants
		}
		// UnionData has no server field: the real leader owns the local signup realm.
		if Get(leader, 1061) != serverID {
			continue
		}
		entry := UnionAreaWarEntry{Union: g.ID, ServerID: Get(leader, 1061), Name: g.Name, Flag: g.Flag, Members: map[int64]string{}}
		for id, m := range g.Members {
			if e.Sec() >= start+24*3600 && m.Joined > start+24*3600 {
				continue
			}
			r := players[m.Account]
			if r == nil || r.ID != id || r.Account != m.Account {
				return nil, ErrUnionParticipants
			}
			if Get(r, 1061) != entry.ServerID || Get(r, Key(2004, 1022)) == 0 {
				continue
			}
			entry.Members[id] = m.Account
			for _, kind := range e.Config.Tables["SoldierType"] {
				n := max(int64(0), Get(r, Key(55099, kind.N("tid"))))
				if entry.Power > 9007199254740991-n {
					return nil, Deny("territory signup power overflow")
				}
				entry.Power += n
			}
		}
		if len(entry.Members) > 0 {
			v.Entries = append(v.Entries, entry)
		}
	}
	sort.Slice(v.Entries, func(i, j int) bool {
		a, b := v.Entries[i], v.Entries[j]
		if a.Power != b.Power {
			return a.Power > b.Power
		}
		return a.Union < b.Union
	})
	if e.Sec() >= start+24*3600 {
		v.Frozen = e.Sec()
	}
	if err = writePrivate(shared, key, v); err != nil {
		return nil, err
	}
	return v, nil
}
func (e *Engine) UnionAreaWarFoundation(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != UnionAreaWarActivityID || Get(actor, Key(2004, 1022)) == 0 || Get(actor, 1061) <= 0 {
		return nil, Deny("territory activity unavailable")
	}
	v, err := e.unionAreaWarWorld(shared, players, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	uid, selfRank, group := int64(0), int64(0), int64(0)
	if g != nil && g.Members[actor.ID].Account == actor.Account {
		uid = g.ID
		for i, row := range v.Entries {
			if row.Union == uid && row.Members[actor.ID] == actor.Account && (v.Frozen == 0 || g.Members[actor.ID].Joined <= v.Period+24*3600) {
				selfRank = int64(i + 1)
				if selfRank <= unionAreaWarCutoff {
					group = int64(i/7 + 1)
				}
				break
			}
		}
	}
	count := min(int64(len(v.Entries)), unionAreaWarCutoff)
	groups := (count + 6) / 7
	switch op {
	case "baseInfo":
		out := map[string]any{"unionId": uid, "selfRank": selfRank, "cutOff": unionAreaWarCutoff, "group": group, "rankId": int64(1), "canWorship": false}
		if err := e.territoryFinalBase(shared, actor, players, out); err != nil {
			return nil, err
		}
		return out, nil
	case "groupDanInfo":
		if v.Frozen == 0 {
			return nil, Deny("territory grouping not frozen")
		}
		if groups == 0 {
			return nil, Deny("territory grouping has no participants")
		}
		list := []any{}
		for i := int64(1); i <= groups; i++ {
			list = append(list, map[string]any{"groupId": i, "danId": int64(1)})
		}
		return map[string]any{"groupMsgs": list}, nil
	case "group_info":
		if v.Frozen == 0 {
			return nil, Deny("territory grouping not frozen")
		}
		gid, dan := args.N("groupId"), args.N("danId")
		if gid == 0 && dan == 0 {
			gid, dan = group, 1
		}
		if gid < 1 || gid > groups || dan != 1 {
			return nil, Deny("unknown territory group")
		}
		rows := []any{}
		for i, row := range v.Entries {
			if int64(i) >= count {
				break
			}
			if int64(i/7+1) != gid {
				continue
			}
			rows = append(rows, map[string]any{"unionId": row.Union, "unionName": row.Name, "flag": row.Flag, "serverId": row.ServerID, "rank": int64(i%7 + 1), "damage": int64(0), "upType": int64(0)})
		}
		return map[string]any{"groupId": gid, "danId": dan, "groupInfo": rows}, nil
	default:
		return nil, Deny("territory operation unavailable")
	}
}
