package gameplay

import "shiguang/pkg/storage"

// Caller holds the world and actor transaction. Never infer a team score from
// a client request, inventory balance, or an old teammate projection.
func (e *Engine) TeamWestLandTaskProject(world, actor *storage.Role) error {
	s, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return err
	}
	p, err := e.activityProgress(actor, 867)
	if err != nil {
		return err
	}
	personal, team := int64(0), int64(0)
	if s.Begin == p.Period {
		if u := s.Users[actor.ID]; u != nil && u.Account == actor.Account {
			if g := s.Teams[u.Team]; g != nil && g.Members[actor.ID] == actor.Account {
				personal, team = u.Score, g.TotalScore
			}
		}
	}
	for _, task := range journeyTaskRows(867) {
		p.Progress[task.ID] = personal
		if task.Source == 2 {
			p.Progress[task.ID] = team
		}
	}
	return saveActivityProgress(actor, 867, p)
}

func (e *Engine) TeamWestLandTaskClaim(world, actor *storage.Role, ids []int64, fund, all bool) (*Award, error) {
	if _, err := e.genericDefinition(actor, 867); err != nil {
		return nil, err
	}
	if !e.activityOpen() {
		return nil, Deny("teamWestLand tasks closed")
	}
	if err := e.TeamWestLandTaskProject(world, actor); err != nil {
		return nil, err
	}
	p, err := e.activityProgress(actor, 867)
	if err != nil {
		return nil, err
	}
	rows := map[int64]journeyTask{}
	for _, t := range journeyTaskRows(867) {
		rows[t.ID] = t
	}
	if all {
		ids = nil
		for _, t := range journeyTaskRows(867) {
			if p.Progress[t.ID] >= t.Target && (!p.Claim[objectiveKey(t.ID, 0)] || fund && p.Tiers[t.Source] && !p.Claim[objectiveKey(t.ID, 1)]) {
				ids = append(ids, t.ID)
			}
		}
	}
	if len(ids) == 0 || len(ids) > len(rows) {
		return nil, Deny("invalid west land task list")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		t, ok := rows[id]
		if !ok || seen[id] || p.Progress[id] < t.Target {
			return nil, Deny("west land objective incomplete")
		}
		seen[id] = true
	}
	award := NewAward()
	changed := false
	for _, id := range ids {
		t := rows[id]
		for tier := int64(0); tier <= 1; tier++ {
			key := objectiveKey(id, tier)
			if p.Claim[key] || tier == 1 && (!fund || !p.Tiers[t.Source]) {
				continue
			}
			slots := t.Normal
			if tier == 1 {
				slots = t.Paid[0]
			}
			if err = e.grantActivitySlots(actor, award, slots, nil, 1); err != nil {
				return nil, err
			}
			p.Claim[key] = true
			changed = true
		}
	}
	if !changed {
		return nil, Deny("west land tasks already claimed")
	}
	if err = saveActivityProgress(actor, 867, p); err != nil {
		return nil, err
	}
	return award, nil
}
