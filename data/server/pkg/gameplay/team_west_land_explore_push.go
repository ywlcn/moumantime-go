package gameplay

import "shiguang/pkg/storage"

type TeamWestLandExplorePush struct {
	World                               string `json:"-" msgpack:"-"`
	Begin, Team, Sender, Chapter, Point int64
}

func TeamWestLandExploreNotifications(world *storage.Role, sender, chapter, point int64) (map[string]*TeamWestLandExplorePush, error) {
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	out := map[string]*TeamWestLandExplorePush{}
	u := p.Users[sender]
	if u == nil {
		return out, nil
	}
	t := p.Teams[u.Team]
	if t == nil {
		return out, nil
	}
	for id, account := range t.Members {
		if id != sender {
			out[account] = &TeamWestLandExplorePush{World: world.Account, Begin: p.Begin, Team: t.Number, Sender: sender, Chapter: chapter, Point: point}
		}
	}
	return out, nil
}
func (e *Engine) RefreshTeamWestLandExplorePush(actor, world *storage.Role, n *TeamWestLandExplorePush) (any, error) {
	if n == nil || n.World != world.Account || Get(actor, Key(2004, 8030)) == 0 {
		return nil, nil
	}
	rules, err := TeamWestLandBoundTeamRules(world)
	if IsRefusal(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rules.Begin != n.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End {
		return nil, nil
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	t := p.Teams[n.Team]
	if p.Begin != n.Begin || t == nil || t.Members[actor.ID] != actor.Account || t.Members[n.Sender] == "" {
		return nil, nil
	}
	out := map[string]any{"activityId": int64(867), "teammate": e.westLandMemberView(&p, t, n.Sender), "teamRank": int64(0), "teamScore": t.TotalScore}
	if c := t.Chapters[n.Chapter]; c != nil {
		if point := c.Points[n.Point]; point != nil && point.N("status") >= 2 {
			out["pointData"] = point
		}
	}
	return out, nil
}
