package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type fourSeaMarquee struct {
	Sequence, Server, Region int64
	Data                     map[string]any
}
type FourSeaLocalNotice struct {
	Account string
	Opcode  int
	Data    *FourSeaLocalPush
}
type FourSeaLocalPush struct {
	World                                                               string
	Begin, Receiver, Server, Team, Region, EventID, Life, Hit, Sequence int64
	Opcode                                                              int
	Kind                                                                int64
	Data                                                                map[string]any
}

func (n *FourSeaLocalPush) SharedAccount() string { return n.World }
func (n *FourSeaLocalPush) RefreshForRole(e *Engine, world, actor *storage.Role) (int, any, error) {
	if n == nil || world == nil || actor == nil || n.World != world.Account || actor.ID != n.Receiver {
		return 0, nil, nil
	}
	begin, end, _ := e.activityPeriod()
	if begin != n.Begin || e.Sec() >= end || Get(actor, 1061) != n.Server || Get(actor, Key(2004, 2066)) == 0 {
		return 0, nil, nil
	}
	p, err := readPrivate[*fourSeaLocalUser](actor, "fourSea:local:866")
	if err != nil {
		return 0, nil, err
	}
	if p == nil || p.Begin != begin || !p.Active {
		return 0, nil, nil
	}
	teams, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return 0, nil, err
	}
	u := teams.Users[actor.ID]
	if teams.Begin != begin || u == nil || u.Account != actor.Account {
		return 0, nil, nil
	}
	switch n.Opcode {
	case 1009:
		data, err := e.FourSeaLocalPlayerData(actor, world)
		return 1009, map[string]any{"activityId": int64(866), "playerData": data}, err
	case 1350036:
		if n.Team == 0 || u.Team != n.Team {
			return 0, nil, nil
		}
		if n.Kind == 5 {
			social, err := e.fourSeaSocial(world, begin)
			if err != nil {
				return 0, nil, err
			}
			h := social.Help[fourSeaHelpKey(actor.ID, n.EventID)]
			if h == nil || !h.Done || h.Claimed {
				return 0, nil, nil
			}
		}
		return n.Opcode, map[string]any{"type": n.Kind}, nil
	case 1350040:
		if p.Region != n.Region || p.Life != n.Life {
			return 0, nil, nil
		}
		if n.Kind == 0 {
			return n.Opcode, map[string]any{"type": int64(0), "remainBlood": p.Blood}, nil
		}
		if n.Kind == 2 {
			if p.Step != n.EventID || p.Event != nil && p.Event.ID != n.EventID {
				return 0, nil, nil
			}
			blood := int64(0)
			if p.Event != nil && p.Event.Target != nil {
				blood = p.Event.Target.Blood
			}
			if p.Event != nil && p.Event.Player != nil {
				blood = gameconfig.Number(p.Event.Player["blood"])
			}
			return n.Opcode, map[string]any{"type": int64(2), "remainBlood": blood}, nil
		}
		return n.Opcode, map[string]any{"type": int64(1)}, nil
	case 1350042:
		if p.Region != n.Region || p.Life != n.Life || p.HitSequence != n.Hit || p.Blood != 0 || p.ReviveAt <= e.Sec() {
			return 0, nil, nil
		}
		return n.Opcode, n.Data, nil
	case 1350043:
		if p.Region != n.Region {
			return 0, nil, nil
		}
		social, err := e.fourSeaSocial(world, begin)
		if err != nil {
			return 0, nil, err
		}
		for _, notice := range social.Notices {
			if notice.Sequence == n.Sequence && notice.Server == n.Server && notice.Region == n.Region {
				return n.Opcode, map[string]any{"marquee": []any{notice.Data}}, nil
			}
		}
	}
	return 0, nil, nil
}

// Called inside the real command transaction and, for mutations, inside LimitedReceipt.
// No notices escape the handler until the entire role/world transaction commits.
func (e *Engine) LocalFourSeaWithNotices(world, boats, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []FourSeaLocalNotice, error) {
	before := map[string]*fourSeaLocalUser{}
	for a, r := range roles {
		p, err := readPrivate[*fourSeaLocalUser](r, "fourSea:local:866")
		if err != nil {
			return nil, nil, err
		}
		before[a] = p
	}
	begin, _, _ := e.activityPeriod()
	oldSocial, err := e.fourSeaSocial(world, begin)
	if err != nil {
		return nil, nil, err
	}
	out, err := e.LocalFourSea(world, boats, actor, roles, op, args)
	if err != nil {
		return nil, nil, err
	}
	social, err := e.fourSeaSocial(world, begin)
	if err != nil {
		return nil, nil, err
	}
	teams, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, nil, err
	}
	notices := []FourSeaLocalNotice{}
	oldHelp, _ := json.Marshal(oldSocial.Help)
	newHelp, _ := json.Marshal(social.Help)
	markedChangedTeams := map[int64]bool{}
	for account, role := range roles {
		if prior := before[account]; prior != nil && prior.Sign != nil {
			current, er := readPrivate[*fourSeaLocalUser](role, "fourSea:local:866")
			if er != nil {
				return nil, nil, er
			}
			if current != nil && teams.Users[role.ID] != nil {
				old, _ := json.Marshal(prior.Event)
				next, _ := json.Marshal(current.Event)
				if string(old) != string(next) {
					markedChangedTeams[teams.Users[role.ID].Team] = true
				}
			}
		}
	}
	for account, r := range roles {
		u := teams.Users[r.ID]
		if u == nil || u.Account != account {
			continue
		}
		p, err := readPrivate[*fourSeaLocalUser](r, "fourSea:local:866")
		if err != nil {
			return nil, nil, err
		}
		if p == nil || p.Begin != begin || !p.Active {
			continue
		}
		add := func(opcode int, kind, event, seq int64, data map[string]any) {
			notices = append(notices, FourSeaLocalNotice{Account: account, Opcode: opcode, Data: &FourSeaLocalPush{World: world.Account, Begin: begin, Receiver: r.ID, Server: Get(r, 1061), Team: u.Team, Region: p.Region, EventID: event, Life: p.Life, Hit: p.HitSequence, Opcode: opcode, Kind: kind, Sequence: seq, Data: data}})
		}
		prior := before[account]
		if prior != nil && prior.Begin == begin {
			if prior.HitSequence != p.HitSequence {
				add(1009, 0, 0, 0, nil)
				add(1350040, 0, 0, 0, nil)
				if p.Blood == 0 {
					add(1350042, 0, 0, 0, map[string]any{"enemyName": actor.Attributes["7001"], "damage": prior.Blood - p.Blood, "regionId": p.Region})
				}
			}
			oldLogs, _ := json.Marshal(prior.Logs)
			newLogs, _ := json.Marshal(p.Logs)
			if string(oldLogs) != string(newLogs) || prior.HitSequence != p.HitSequence {
				add(1350040, 1, 0, 0, nil)
			}
			if op == "logHelpAttack" && args.N("playerId") == r.ID {
				add(1009, 0, 0, 0, nil)
				if prior.Event != nil {
					add(1350040, 2, prior.Event.ID, 0, nil)
				}
			}
			if prior.Event != nil && prior.Event.TargetID > 0 && account != actor.Account {
				old, _ := json.Marshal(prior.Event)
				next, _ := json.Marshal(p.Event)
				if string(old) != string(next) {
					add(1009, 0, 0, 0, nil)
					add(1350040, 2, prior.Event.ID, 0, nil)
				}
			}
		}
		if (string(oldHelp) != string(newHelp) || len(markedChangedTeams) > 0) && u.Team > 0 {
			changed := markedChangedTeams[u.Team]
			for key, h := range social.Help {
				if h.Team != u.Team {
					continue
				}
				a, _ := json.Marshal(h)
				b, _ := json.Marshal(oldSocial.Help[key])
				if string(a) != string(b) {
					changed = true
				}
				old := oldSocial.Help[key]
				if h.Owner == r.ID && h.Done && !h.Claimed && (old == nil || !old.Done) {
					add(1350036, 5, h.Event.ID, 0, nil)
				}
			}
			if changed {
				add(1350036, 4, 0, 0, nil)
			}
		}
		for _, notice := range social.Notices {
			if notice.Sequence > oldSocial.NoticeSequence && notice.Server == Get(r, 1061) && notice.Region == p.Region {
				add(1350043, 0, 0, notice.Sequence, nil)
			}
		}
	}
	return out, notices, nil
}
