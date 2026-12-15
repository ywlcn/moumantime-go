package progression

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
)

// Resolve the actual members displayed in the requested real group, then recheck
// membership under the same multi-role transaction as the returned group data.
func (m *Module) sixCampGroupDetail(world, account string, roleID int64, args gameconfig.Row) (any, error) {
	if args.N("activityId") == gameplay.SixCampPeakActivityID {
		return m.sixCampPeakGroupList(world, account, roleID, args)
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return m.Context.Initialize(account) }}
	shared, err := m.Context.Store.LoadOrCreate(world, makers[world])
	if err != nil {
		return nil, err
	}
	actor, err := m.Context.Store.LoadOrCreate(account, makers[account])
	if err != nil {
		return nil, err
	}
	if actor.ID != roleID {
		return nil, gameplay.Deny("six camp role mismatch")
	}
	initial, err := m.Context.Engine.SixCampBase(shared, actor, "getGroupList", args)
	if err != nil {
		return nil, err
	}
	unions, err := gameplay.ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	for _, raw := range initial.(map[string]any)["groupInfoList"].([]any) {
		row := gameconfig.Row(raw.(map[string]any))
		g := unions.Guilds[row.N("unionId")]
		leader, ok := g.Members[g.Leader]
		if !ok || leader.Account == "" {
			return nil, gameplay.Deny("six camp leader unavailable")
		}
		for _, member := range g.Members {
			acc := member.Account
			makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
		}
	}
	var data any
	changed := []string{}
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if rs[account].ID != roleID {
			return gameplay.Deny("six camp role mismatch")
		}
		var er error
		data, er = m.Context.Engine.SixCampBase(rs[world], rs[account], "getGroupList", args)
		if er != nil {
			return er
		}
		current, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		players := []*storage.Role{}
		for _, raw := range data.(map[string]any)["groupInfoList"].([]any) {
			g := current.Guilds[gameconfig.Row(raw.(map[string]any)).N("unionId")]
			for id, member := range g.Members {
				p := rs[member.Account]
				if p == nil || p.ID != id {
					return gameplay.Deny("six camp group members changed; retry")
				}
				players = append(players, p)
				changed = append(changed, member.Account)
			}
		}
		if len(players) > 0 {
			if er = m.Context.Engine.SixCampGroupClock(rs[world], players[0], players[1:]); er != nil {
				return er
			}
			data, er = m.Context.Engine.SixCampBase(rs[world], rs[account], "getGroupList", args)
			if er != nil {
				return er
			}
		}
		for _, raw := range data.(map[string]any)["groupInfoList"].([]any) {
			row := raw.(map[string]any)
			g := current.Guilds[gameconfig.Row(row).N("unionId")]
			leader, ok := g.Members[g.Leader]
			r := rs[leader.Account]
			if !ok || r == nil || r.ID != g.Leader {
				return gameplay.Deny("six camp leader changed; retry")
			}
			// Legacy/new roles may not have chosen a nickname. Identity and guild
			// membership above are authoritative; an optional display name is not.
			name, _ := r.Attributes["7001"].(string)
			row["masterName"] = name
			score, er := m.Context.Engine.SixCampGroupMemberScore(rs[world], rs, g.ID)
			if er != nil {
				return er
			}
			row["memberScore"] = score
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, acc := range changed {
		m.Context.MarkChanged(acc)
		if err = m.sixCampQueueMarches(roles[world], roles[acc], world); err != nil {
			return nil, err
		}
	}
	return data, err
}
