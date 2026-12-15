package gameplay

import "shiguang/pkg/storage"

func (e *Engine) TeamWestLandFundState(world, actor *storage.Role, roles map[string]*storage.Role, rules TeamWestLandTeamRules) (map[string]any, error) {
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	state := map[string]any{"reward": &Award{IDs: []int64{Key(13005, 100001)}, Counts: []int64{10}}, "activatedCount": int64(0), "requiredActivatedCount": int64(2), "teamScore": int64(0), "requiredTeamScore": int64(100), "canReceive": false, "received": false}
	u := p.Users[actor.ID]
	if p.Begin != rules.Begin || u == nil || u.Account != actor.Account {
		return state, nil
	}
	t := p.Teams[u.Team]
	if t == nil || t.Members[actor.ID] != actor.Account {
		return state, nil
	}
	count := int64(0)
	for id, account := range t.Members {
		r := roles[account]
		if r == nil || r.ID != id {
			continue
		}
		progress, er := e.activityProgress(r, 867)
		if er != nil {
			return nil, er
		}
		if progress.Period == rules.Begin && progress.Tiers[2] && progress.Buys["2"] > 0 {
			count++
		}
	}
	received := t.Explorers[actor.ID] != nil && t.Explorers[actor.ID].FundClaimed
	state["activatedCount"], state["teamScore"], state["received"] = count, t.TotalScore, received
	state["canReceive"] = count == 2 && t.TotalScore >= 100 && !received && t.Explorers[actor.ID] != nil
	return state, nil
}

func teamWestLandDefinition() ActivityDefinition {
	return activityDefinitionByID(867)
}

// Fund entitlement is the generic shop's committed purchase receipt. All current
// members are read in the same transaction; no request can assert a purchase.
func (e *Engine) TeamWestLandFundClaim(world, actor *storage.Role, roles map[string]*storage.Role, rules TeamWestLandTeamRules) (any, error) {
	if e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand fund unavailable")
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	u := p.Users[actor.ID]
	if p.Begin != rules.Begin || u == nil || u.Account != actor.Account {
		return nil, Deny("teamWestLand membership required")
	}
	t := p.Teams[u.Team]
	if t == nil || t.Members[actor.ID] != actor.Account || len(t.Members) != 2 || t.TotalScore < 100 {
		return nil, Deny("teamWestLand fund team requirement")
	}
	for id, account := range t.Members {
		r := roles[account]
		if r == nil || r.ID != id {
			return nil, Deny("teamWestLand fund membership changed")
		}
		progress, er := e.activityProgress(r, 867)
		if er != nil {
			return nil, er
		}
		if progress.Period != rules.Begin || !progress.Tiers[2] || progress.Buys["2"] < 1 {
			return nil, Deny("teamWestLand team fund purchase required")
		}
	}
	x := t.Explorers[actor.ID]
	if x == nil || x.FundClaimed {
		return nil, Deny("teamWestLand fund reward unavailable")
	}
	reward := NewAward()
	if err = e.Grant(actor, reward, 100001, 10); err != nil {
		return nil, err
	}
	x.FundClaimed = true
	if err = writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		return nil, err
	}
	return map[string]any{"reward": reward, "activatedCount": int64(2), "requiredActivatedCount": int64(2), "teamScore": t.TotalScore, "requiredTeamScore": int64(100), "canReceive": false, "received": true}, nil
}
