package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Peak groups are independent from the normal 147 world. This local matching
// rule allocates the first twelve frozen candidates to one map-2 group.
// Battle scores remain zero until independent peak battle producers exist.
func (e *Engine) SixCampPeakGroupList(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampPeakActivityID || args.N("floorId") != 10000 || args.N("groupId") != e.GroupID() {
		return nil, Deny("unknown peak group")
	}
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": SixCampPeakActivityID})
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if e.Sec() < start+86400 {
		return nil, Deny("peak grouping not open")
	}
	rank := base.(map[string]any)["selfRank"].(int64)
	if rank < 1 || rank > 12 {
		return nil, Deny("frozen peak membership required")
	}
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	list := []any{}
	for i, c := range st.Candidates {
		if i >= 12 {
			break
		}
		g := u.Guilds[c.UnionID]
		if g == nil || len(g.Members) == 0 {
			continue
		}
		leader, ok := g.Members[g.Leader]
		if !ok || leader.Account == "" {
			return nil, Deny("peak leader unavailable")
		}
		name := ""
		if players != nil {
			p := players[leader.Account]
			if p == nil || p.ID != g.Leader {
				return nil, ErrUnionParticipants
			}
			name, _ = p.Attributes["7001"].(string)
		}
		members := 0
		for _, id := range c.Members {
			if _, ok := g.Members[id]; ok {
				members++
			}
		}
		list = append(list, map[string]any{"unionId": g.ID, "unionName": g.Name, "flag": g.Flag, "serverId": c.ServerID, "masterName": name, "memberNum": members, "rank": int64(i + 1), "camp": int64(101 + i), "bloc": int64(0), "memberScore": int64(0), "cityScore": int64(0)})
	}
	return map[string]any{"floorId": int64(10000), "groupId": e.GroupID(), "groupInfoList": list, "winBloc": int64(0)}, nil
}
