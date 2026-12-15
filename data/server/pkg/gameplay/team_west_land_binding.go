package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const TeamWestLandRulesKey = "teamWestLand:rules:867"

// Marking does not consume the team creation price or exploration energy rules.
// Require only the authoritative period that the existing point belongs to.
func TeamWestLandBoundMarkRules(world *storage.Role) (TeamWestLandMarkRules, error) {
	rules, err := readPrivate[TeamWestLandMarkRules](world, TeamWestLandRulesKey)
	if err != nil {
		return rules, err
	}
	if rules.Begin <= 0 || rules.End <= rules.Begin {
		return rules, Deny("teamWestLand authoritative period unavailable")
	}
	return rules, nil
}

func TeamWestLandBoundTeamRules(world *storage.Role) (TeamWestLandTeamRules, error) {
	rules, err := readPrivate[TeamWestLandTeamRules](world, TeamWestLandRulesKey)
	if err != nil {
		return rules, err
	}
	if !rules.valid() {
		return rules, Deny("teamWestLand authoritative rules unavailable")
	}
	return rules, nil
}

// Private delivery marker. Never encode World/Account metadata on the wire.
// The message flush layer must resolve it from committed storage before send.
type TeamWestLandTeamPush struct {
	World string `json:"-" msgpack:"-"`
	Begin int64  `json:"-" msgpack:"-"`
	Team  int64  `json:"-" msgpack:"-"`
	Kind  int64  `json:"-" msgpack:"-"`
}

func TeamWestLandTeamNotifications(world *storage.Role, before []byte, op string, args gameconfig.Row) (map[string]*TeamWestLandTeamPush, error) {
	var old TeamWestLandExploreState
	if len(before) > 0 {
		if err := json.Unmarshal(before, &old); err != nil {
			return nil, err
		}
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	result := map[string]*TeamWestLandTeamPush{}
	encode := func(p *TeamWestLandExploreState, id int64) string {
		u := p.Users[id]
		if u == nil {
			return ""
		}
		b, _ := json.Marshal([]any{u, p.Teams[u.Team]})
		return string(b)
	}
	for id, u := range p.Users {
		if encode(&old, id) == encode(&p, id) {
			continue
		}
		kind := int64(0)
		previous := old.Users[id]
		team := u.Team
		if previous != nil && previous.Team != 0 && u.Team == 0 {
			team = previous.Team
			kind = 2
			if op == "teamKickOut" {
				kind = 1
			}
		}
		if u.Team != 0 && (previous == nil || previous.Team != u.Team) {
			kind = 3
		}
		result[u.Account] = &TeamWestLandTeamPush{World: world.Account, Begin: p.Begin, Team: team, Kind: kind}
	}
	if op == "teamApplyVerify" && !args.B("approved") {
		for _, id := range args["userIds"].([]int64) {
			if u := p.Users[id]; u != nil {
				result[u.Account] = &TeamWestLandTeamPush{World: world.Account, Begin: p.Begin, Team: args.N("teamNo"), Kind: 6}
			}
		}
	}
	return result, nil
}

func (e *Engine) RefreshTeamWestLandTeamPush(actor, world *storage.Role, n *TeamWestLandTeamPush) (any, error) {
	if n == nil || world.Account != n.World {
		return nil, nil
	}
	rules, err := TeamWestLandBoundMarkRules(world)
	if IsRefusal(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rules.Begin != n.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, nil
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != n.Begin {
		return nil, nil
	}
	u := p.Users[actor.ID]
	if u == nil || u.Account != actor.Account {
		return nil, nil
	}
	kind := n.Kind
	var team any = teamWestLandTeamView(&p, p.Teams[u.Team])
	if kind == 6 {
		target := p.Teams[n.Team]
		if target != nil && target.Applicants[actor.ID] == actor.Account {
			return nil, nil
		}
		team = map[string]any{"teamNo": n.Team}
	} else if u.Team != 0 {
		if kind == 1 || kind == 2 {
			kind = 0
		}
	} else {
		if kind == 3 {
			kind = 2
		}
	}
	return map[string]any{"activityId": TeamWestLandActivityID, "changeType": kind, "userData": teamWestLandUserView(&p, actor.ID), "teamData": team}, nil
}
