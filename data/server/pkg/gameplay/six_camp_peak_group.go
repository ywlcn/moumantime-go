package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SixCampPeakActivityGroup(shared, actor *storage.Role) (any, error) {
	if _, err := e.SixCampPeakBootstrap(shared, actor, "getPeakCampJoinList", gameconfig.Row{"activityId": SixCampPeakActivityID}); err != nil {
		return nil, err
	}
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	rows, members := []any{}, []any{}
	var uid, exp int64
	if own := u.ForRole(actor.ID); own != nil {
		uid = own.ID
		exp = own.Exp
	}
	for i, c := range st.Candidates {
		if i >= 12 {
			break
		}
		g := u.Guilds[c.UnionID]
		if g == nil {
			continue
		}
		rows = append(rows, map[string]any{"unionId": g.ID, "unionName": g.Name, "serverId": c.ServerID})
		for _, id := range c.Members {
			members = append(members, map[string]any{"playerId": id, "pos": g.Members[id].Job})
		}
	}
	group := int64(0)
	if len(rows) > 0 && e.Sec() >= st.Period+86400 {
		group = e.GroupID()
	}
	return map[string]any{"groupId": group, "activityCnt": int64(1), "serverList": e.ServerList(), "unionInfoList": rows, "joinMemberList": members, "myUnionId": uid, "unionExp": exp}, nil
}
