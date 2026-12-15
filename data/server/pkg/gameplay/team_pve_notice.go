package gameplay

import (
	"crypto/sha256"
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// This metadata never goes on the wire: delayed exit notifications must not
// clear a newly joined party, even if the player later leaves that party too.
type TeamPveNoticePush struct {
	TeamStateHash                    [32]byte
	World, Account                   string
	Audience, Revision, Week, TeamID int64
	Kind                             int
	Type, PlayerID, Captain          int64
}

func teamPveNoticeHash(team TeamPveTeam) [32]byte {
	data, _ := json.Marshal(team)
	return sha256.Sum256(data)
}

// Stateful deltas are scoped to their durable party and relevant operation
// state. Member changes cannot swallow the current battle or vote result.
type TeamPveStatePush struct {
	Kind                             int
	World, Account                   string
	Audience, Revision, Week, TeamID int64
	StateHash                        [32]byte
	Data                             any
}

func teamPveRecordHash(team *teamPveRecord, kind int) [32]byte {
	var projection any = team
	switch kind {
	case 601554:
		projection = team.Team.TeamState
	case 601555:
		if team.Combat != nil {
			projection = []any{team.Combat.Attempt, team.Combat.LastBattle, team.Combat.Finished, team.Team.Storey}
		}
	case 601556:
		if team.Combat != nil {
			projection = []any{team.Team.Storey, team.Combat.BuffOptions, team.Combat.BuffSelected, team.Combat.BuffDeadline}
		}
	case 601557:
		for _, m := range team.Team.Teammate {
			if m.PlayerID == team.Team.Captain {
				projection = []int64{team.Team.Captain, m.State}
				break
			}
		}
	}
	data, _ := json.Marshal(projection)
	return sha256.Sum256(data)
}

func (e *Engine) TeamPveStateNotice(shared, actor *storage.Role, kind int, data any) (*TeamPveStatePush, error) {
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	teamID := l.Membership[actor.ID]
	team := l.Teams[teamID]
	if team == nil || team.Accounts[actor.ID] != actor.Account {
		return nil, nil
	}
	return &TeamPveStatePush{Kind: kind, World: shared.Account, Account: actor.Account, Audience: actor.ID, Revision: actor.State["teamPve:membershipRevision"], Week: l.Week, TeamID: teamID, StateHash: teamPveRecordHash(team, kind), Data: data}, nil
}

func (e *Engine) RefreshTeamPveStateNotice(actor, shared *storage.Role, p *TeamPveStatePush) (any, error) {
	if p.World != shared.Account || p.Account != actor.Account || p.Audience != actor.ID || p.Revision != actor.State["teamPve:membershipRevision"] {
		return nil, nil
	}
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	team := l.Teams[p.TeamID]
	if l.Week != p.Week || l.Membership[actor.ID] != p.TeamID || team == nil || team.Accounts[actor.ID] != actor.Account || teamPveRecordHash(team, p.Kind) != p.StateHash {
		return nil, nil
	}
	if p.Kind == 601555 {
		previous, ok := p.Data.(map[string]any)
		if !ok {
			return nil, nil
		}
		out := make(map[string]any, len(previous))
		for key, value := range previous {
			out[key] = value
		}
		out["team"] = e.teamPveView(team, actor.ID)
		out["buffOptions"] = append([]int64{}, team.Team.BuffOptions...)
		return out, nil
	}
	return p.Data, nil
}

func (e *Engine) TeamPveCommandNotices(shared, actor *storage.Role, roles map[string]*storage.Role, before *TeamPveTeam, op string, args gameconfig.Row) ([]*TeamPveNoticePush, error) {
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	var out []*TeamPveNoticePush
	add := func(teamID, audience, kind, typ, player, captain int64) {
		for account, role := range roles {
			if role.ID == audience && account != shared.Account {
				notice := &TeamPveNoticePush{World: shared.Account, Account: account, Audience: audience, Revision: role.State["teamPve:membershipRevision"], Week: l.Week, TeamID: teamID, Kind: int(kind), Type: typ, PlayerID: player, Captain: captain}
				if kind == 601553 && l.Teams[teamID] != nil {
					notice.TeamStateHash = teamPveNoticeHash(l.Teams[teamID].Team)
				}
				out = append(out, notice)
				break
			}
		}
	}
	if before != nil {
		typ, player := int64(0), actor.ID
		switch op {
		case "teamKick":
			typ, player = 1, args.N("playerId")
		case "teamLeave":
			typ = 2
		case "teamDissolve":
			typ = 3
		}
		if typ != 0 {
			for _, member := range before.Teammate {
				add(before.TeamID, member.PlayerID, 601552, typ, player, 0)
			}
		}
		if current := l.Teams[before.TeamID]; current != nil && current.Team.Captain != before.Captain {
			for _, member := range current.Team.Teammate {
				add(before.TeamID, member.PlayerID, 601553, 0, 0, current.Team.Captain)
			}
		}
	}
	if op == "teamJoin" {
		if team := l.Teams[args.N("teamId")]; team != nil && team.Applications[actor.ID].PlayerID == actor.ID {
			add(team.Team.TeamID, team.Team.Captain, 601552, 4, actor.ID, 0)
		}
	}
	return out, nil
}

func (e *Engine) RefreshTeamPveNotice(actor, shared *storage.Role, p *TeamPveNoticePush) (any, error) {
	if p.World != shared.Account || p.Account != actor.Account || p.Audience != actor.ID || actor.State["teamPve:membershipRevision"] != p.Revision {
		return nil, nil
	}
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	if l.Week != p.Week {
		return nil, nil
	}
	membership := l.Membership[actor.ID]
	team := l.Teams[p.TeamID]
	if p.Kind == 601553 {
		if membership != p.TeamID || team == nil || team.Team.Captain != p.Captain || teamPveNoticeHash(team.Team) != p.TeamStateHash {
			return nil, nil
		}
		return map[string]any{"captain": team.Team.Captain, "opTime": team.Team.OpTime}, nil
	}
	if p.Type == 4 {
		if membership != p.TeamID || team == nil || team.Team.Captain != actor.ID || team.Applications[p.PlayerID].PlayerID != p.PlayerID || l.Membership[p.PlayerID] != 0 {
			return nil, nil
		}
	} else if p.Type == 3 {
		if membership != 0 || team != nil {
			return nil, nil
		}
	} else {
		if actor.ID == p.PlayerID {
			if membership != 0 {
				return nil, nil
			}
		} else if membership != p.TeamID {
			return nil, nil
		}
		if l.Membership[p.PlayerID] == p.TeamID {
			return nil, nil
		}
	}
	return map[string]any{"type": p.Type, "playerId": p.PlayerID}, nil
}
