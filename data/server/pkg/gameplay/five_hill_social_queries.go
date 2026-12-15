package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const FiveHillSocialKey = "five-hill:social:863"

// FiveHillSocial is a frozen participation/assistance projection owned by the
// activity producer. Team assignment is explicit: a current union or a gift
// purchase does not establish eligibility for a Five Hill team.
type FiveHillSocial struct {
	Begin, End, ShowEnd, Server int64
	Members                     map[int64]FiveHillSocialMember
	Teams                       map[int64][]int64
	Requests                    []FiveHillHelpRequest
	Traps                       map[int64]FiveHillTrap
}
type FiveHillSocialMember struct {
	Account string
	Team    int64
}
type FiveHillHelpRequest struct {
	AskedAt   int64
	TrapBegin int64
	Info      FiveHillFogInfo
}
type FiveHillFogInfo struct {
	PlayerID  int64 `json:"playerId" msgpack:"playerId"`
	EndTime   int64 `json:"endTime" msgpack:"endTime"`
	EventID   int64 `json:"eventId" msgpack:"eventId"`
	MonsterID int64 `json:"monsterId" msgpack:"monsterId"`
}

func (e *Engine) FiveHillSocialQuery(world, actor *storage.Role, activity int64, op string) (any, error) {
	if activity != FiveHillActivityID || actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 5037)) == 0 {
		return nil, Deny("five hill social access unavailable")
	}
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	now := e.Sec()
	if p.Begin <= 0 || p.End <= p.Begin || p.ShowEnd < p.End || now < p.Begin || now >= p.ShowEnd || p.Server <= 0 || p.Server != Get(actor, 1061) {
		return nil, Deny("five hill social period unavailable")
	}
	m, ok := p.Members[actor.ID]
	if !ok || m.Account != actor.Account || m.Team <= 0 {
		return nil, Deny("five hill frozen team required")
	}
	ids, ok := p.Teams[m.Team]
	if !ok || len(ids) == 0 {
		return nil, Deny("five hill team roster unavailable")
	}
	seen := map[int64]bool{}
	accounts := map[string]bool{}
	for _, id := range ids {
		member, ok := p.Members[id]
		if id <= 0 || id > 9007199254740991 || seen[id] || !ok || member.Team != m.Team || member.Account == "" || accounts[member.Account] {
			return nil, Deny("invalid five hill frozen roster")
		}
		seen[id] = true
		accounts[member.Account] = true
	}
	if !seen[actor.ID] {
		return nil, Deny("five hill reader absent from roster")
	}
	switch op {
	case "getTeamMateIdList":
		return map[string]any{"teamMateIdList": append([]int64{}, ids...)}, nil
	case "getFogAssistList":
		list := []FiveHillFogInfo{}
		requested := map[int64]bool{}
		for _, r := range p.Requests {
			if !seen[r.Info.PlayerID] {
				continue
			}
			if p.Traps != nil {
				trap, active := p.Traps[r.Info.PlayerID]
				if !active || trap.Info != r.Info || (r.TrapBegin != 0 && trap.Begin != r.TrapBegin) {
					continue
				}
			}
			if r.AskedAt < p.Begin || r.AskedAt > now || r.AskedAt >= p.End || r.Info.EndTime <= r.AskedAt || r.Info.EventID < 0 || r.Info.MonsterID < 0 {
				return nil, Deny("invalid five hill help request")
			}
			if r.Info.EndTime <= now {
				continue
			}
			if requested[r.Info.PlayerID] {
				return nil, Deny("duplicate active five hill help request")
			}
			if r.Info.MonsterID > 0 {
				found := false
				if e.Config != nil {
					for _, row := range e.Config.Tables["FiveHillMonster"] {
						if row.N("eventId") == r.Info.EventID && len(row.A("figure_list")) > 0 {
							found = true
							break
						}
					}
				}
				if !found {
					return nil, Deny("five hill monster appearance unavailable")
				}
			}
			requested[r.Info.PlayerID] = true
			list = append(list, r.Info)
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].EndTime < list[j].EndTime })
		return map[string]any{"fogInfoList": list}, nil
	default:
		return nil, Deny("unknown five hill social query")
	}
}
