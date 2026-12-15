package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

const FourSeaTeamKey = "fourSea:teams:866"

type FourSeaTeamRules struct {
	Servers                                                                          map[int64]bool
	Begin, TeamEnd, End                                                              int64
	NameLimit, CreateItem, CreateCount, ApplyLimit, UserApplyLimit, JoinCD, PageSize int64
	CrossServer                                                                      bool
}

func (r FourSeaTeamRules) valid() bool {
	if len(r.Servers) == 0 {
		return false
	}
	return r.Begin > 0 && r.Begin < r.TeamEnd && r.TeamEnd <= r.End && r.End < 9007199254740 && r.NameLimit > 0 && r.NameLimit <= 100 && r.CreateItem > 0 && r.CreateCount >= 0 && r.CreateCount <= 9007199254740991 && r.ApplyLimit > 0 && r.ApplyLimit <= 1000 && r.UserApplyLimit > 0 && r.UserApplyLimit <= 1000 && r.JoinCD >= 0 && r.JoinCD <= r.End-r.Begin && r.PageSize > 0 && r.PageSize <= 100
}
func FourSeaBoundTeamRules(world *storage.Role) (FourSeaTeamRules, error) {
	r, err := readPrivate[FourSeaTeamRules](world, "fourSea:team-rules:866")
	if err == nil && !r.valid() {
		err = Deny("fourSea team schedule unavailable")
	}
	return r, err
}

type FourSeaTeamUser struct {
	Account                                                                 string
	Name                                                                    string
	Team, Server, Union, Power, Integral, IceSoul, Boat, LastLeave, Created int64
	Notify                                                                  map[string]any
}
type FourSeaTeam struct {
	ID, Leader          int64
	Name                string
	Members, Applicants map[int64]bool
	AppliedAt           map[int64]int64
}
type FourSeaTeamState struct {
	Begin, Next int64
	Users       map[int64]*FourSeaTeamUser
	Teams       map[int64]*FourSeaTeam
}
type FourSeaTeamNotice struct {
	Account string
	Opcode  int64
	Data    *FourSeaTeamPush
}

// Private queue marker. Only RefreshFourSeaTeamPush may turn it into wire data.
type FourSeaTeamPush struct {
	World                                  string
	Begin, Receiver, Subject, Opcode, Kind int64
}

func (e *Engine) RefreshFourSeaTeamPush(actor, world *storage.Role, n *FourSeaTeamPush) (any, error) {
	if n == nil || n.World != world.Account || n.Receiver != actor.ID {
		return nil, Deny("fourSea notification identity")
	}
	rules, err := FourSeaBoundTeamRules(world)
	if IsRefusal(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rules.Begin != n.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End || !rules.Servers[Get(actor, 1061)] || Get(actor, Key(2004, 2066)) == 0 {
		return nil, nil
	}
	p, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, err
	}
	u := p.Users[actor.ID]
	if p.Begin != n.Begin || u == nil || u.Account != actor.Account {
		return nil, nil
	}
	team := p.Teams[u.Team]
	if n.Opcode == 1350036 {
		if team != nil {
			return map[string]any{"type": int64(3), "teamInfo": fourSeaTeamView(&p, team)}, nil
		}
		if u.Notify != nil {
			return u.Notify, nil
		}
		return nil, nil
	}
	if n.Opcode != 1350035 || team == nil || team.Leader != actor.ID || p.Users[n.Subject] == nil {
		return nil, nil
	}
	kind := int64(2)
	if n.Kind == 3 {
		if team.Members[n.Subject] {
			return nil, nil
		}
		kind = 3
	} else if team.Applicants[n.Subject] {
		kind = 1
	}
	user := fourSeaTeamUserView(&p, n.Subject)
	if kind == 1 {
		user = fourSeaTeamApplicantView(&p, team, n.Subject)
	}
	return map[string]any{"type": kind, "userData": user}, nil
}

func FourSeaParticipantAccount(world *storage.Role, id int64) (string, error) {
	p, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil || p.Users[id] == nil {
		return "", err
	}
	return p.Users[id].Account, nil
}

func FourSeaTeamParticipants(world *storage.Role) ([]string, error) {
	p, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, err
	}
	accounts := []string{}
	for _, u := range p.Users {
		if u == nil || u.Account == "" {
			return nil, Deny("invalid fourSea member ownership")
		}
		accounts = append(accounts, u.Account)
	}
	sort.Strings(accounts)
	return accounts, nil
}
func fourSeaTeamUserView(p *FourSeaTeamState, id int64) map[string]any {
	u := p.Users[id]
	return map[string]any{"userId": id, "fightValue": u.Power, "integral": u.Integral, "iceSoul": u.IceSoul, "boatId": u.Boat}
}
func fourSeaTeamApplicantView(p *FourSeaTeamState, t *FourSeaTeam, id int64) map[string]any {
	v := fourSeaTeamUserView(p, id)
	// Older private records have no recoverable application time; zero means unknown.
	v["applyTime"] = t.AppliedAt[id]
	return v
}
func fourSeaTeamView(p *FourSeaTeamState, t *FourSeaTeam) any {
	if t == nil {
		return nil
	}
	members, apply := []any{}, []any{}
	ids := []int64{}
	power, ice := int64(0), int64(0)
	for id := range t.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		members = append(members, fourSeaTeamUserView(p, id))
		power += p.Users[id].Power
		ice += p.Users[id].IceSoul
	}
	ids = []int64{}
	for id := range t.Applicants {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		apply = append(apply, fourSeaTeamApplicantView(p, t, id))
	}
	return map[string]any{"teamId": t.ID, "teamName": t.Name, "leaderId": t.Leader, "leaderServerId": p.Users[t.Leader].Server, "fightValue": power, "iceSoul": ice, "rank": int64(0), "members": members, "applyList": apply}
}

// FourSeaTeamCommand manages membership, not exploration. Current prosperity
// comes from Prop 2112 -> DT62099; DT24001 is historical and is never used.
// Caller transacts world, actor and every account returned by Participants.
func (e *Engine) FourSeaTeamCommand(world, actor *storage.Role, roles map[string]*storage.Role, rules FourSeaTeamRules, op string, args gameconfig.Row) (any, []FourSeaTeamNotice, error) {
	refuse := func(s string) (any, []FourSeaTeamNotice, error) { return nil, nil, Deny(s) }
	if !rules.valid() || args.N("activityId") != 866 || e.Sec() < rules.Begin || e.Sec() >= rules.End || actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 2066)) == 0 {
		return refuse("fourSea team unavailable")
	}
	p, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, nil, err
	}
	if p.Begin != rules.Begin {
		p = FourSeaTeamState{Begin: rules.Begin, Next: max(p.Next, rules.Begin*1000)}
	}
	if p.Users == nil {
		p.Users = map[int64]*FourSeaTeamUser{}
	}
	if p.Teams == nil {
		p.Teams = map[int64]*FourSeaTeam{}
	}
	if p.Users[actor.ID] == nil {
		p.Users[actor.ID] = &FourSeaTeamUser{Account: actor.Account}
	}
	if p.Users[actor.ID].Account != actor.Account {
		return refuse("fourSea identity mismatch")
	}
	if !rules.Servers[Get(actor, 1061)] {
		return refuse("fourSea server outside bound activity")
	}
	for id, t := range p.Teams {
		if t == nil || t.ID != id || len(t.Members) < 1 || len(t.Members) > 4 || !t.Members[t.Leader] {
			return refuse("invalid fourSea stored team")
		}
		for member := range t.Members {
			if p.Users[member] == nil || p.Users[member].Team != id {
				return refuse("inconsistent fourSea membership")
			}
		}
		for member := range t.Applicants {
			if p.Users[member] == nil {
				return refuse("invalid fourSea applicant")
			}
		}
	}
	for id, v := range p.Users {
		if v == nil || v.Team != 0 && (p.Teams[v.Team] == nil || !p.Teams[v.Team].Members[id]) {
			return refuse("inconsistent fourSea user membership")
		}
	}
	// Re-read actual peers inside the shared transaction; stale application
	// snapshots cannot retain old server/union eligibility or duplicate assets.
	for id, u := range p.Users {
		if u == nil {
			return refuse("invalid fourSea user")
		}
		r := roles[u.Account]
		if r == nil || r.ID != id || r.Account != u.Account {
			return refuse("fourSea participants changed")
		}
		u.Server = Get(r, 1061)
		u.Union = Get(r, 1052)
		u.Power = Get(r, 62099)
		u.Boat = Get(r, 10125)
		u.Created = max(u.Created, Get(r, 12125))
		if u.Server <= 0 || u.Power < 0 || u.Power > 9007199254740991/4 || u.Integral < 0 || u.IceSoul < 0 || u.IceSoul > 9007199254740991/4 {
			return refuse("invalid fourSea member data")
		}
		// Exploration, when implemented, must commit its score here or through
		// this existing period progress. No inventory or client value fabricates it.
		progress, er := readPrivate[FourSeaBoatProgress](r, "fourSea:boats:866")
		if er != nil {
			return nil, nil, er
		}
		if progress.Begin == rules.Begin {
			if progress.Integral < 0 || progress.Integral > 9007199254740991 {
				return refuse("invalid fourSea period score")
			}
			u.Integral = progress.Integral
		}
	}
	u := p.Users[actor.ID]
	team := p.Teams[u.Team]
	notices := []FourSeaTeamNotice{}
	notice := func(id, opcode int64, data map[string]any) {
		subject := int64(0)
		if user, ok := data["userData"].(map[string]any); ok {
			subject = gameconfig.Row(user).N("userId")
		}
		notices = append(notices, FourSeaTeamNotice{Account: p.Users[id].Account, Opcode: opcode, Data: &FourSeaTeamPush{World: world.Account, Begin: p.Begin, Receiver: id, Subject: subject, Opcode: opcode, Kind: gameconfig.Row(data).N("type")}})
	}
	clear := func(id int64) {
		for _, t := range p.Teams {
			if t.Applicants[id] {
				delete(t.Applicants, id)
				delete(t.AppliedAt, id)
				notice(t.Leader, 1350035, map[string]any{"type": int64(2), "userData": fourSeaTeamUserView(&p, id)})
			}
		}
	}
	cross := func(t *FourSeaTeam, id int64) bool {
		a, b := p.Users[id], p.Users[t.Leader]
		return rules.CrossServer || a.Server == b.Server || a.Union > 0 && a.Union == b.Union
	}
	available := func(id int64) bool {
		v := p.Users[id]
		return v.Team == 0 && (v.LastLeave == 0 || e.Sec()*1000 >= v.LastLeave+rules.JoinCD*1000)
	}
	leave := func(id, kind int64) {
		v := p.Users[id]
		v.Notify = map[string]any{"type": kind, "teamInfo": fourSeaTeamView(&p, team)}
		v.Team = 0
		v.LastLeave = e.Sec() * 1000
		delete(team.Members, id)
		clear(id)
		notice(id, 1350036, v.Notify)
	}
	var out any
	switch op {
	case "teamCreate":
		name, ok := args["teamName"].(string)
		if !ok || strings.TrimSpace(name) == "" || strings.IndexFunc(name, unicode.IsControl) >= 0 || int64(len(utf16.Encode([]rune(name)))) > rules.NameLimit || !available(actor.ID) {
			return refuse("invalid fourSea team creation")
		}
		if u.Created < 0 || u.Created >= 9007199254740991 || len(p.Teams) >= 4096 || p.Next >= 9007199254740991 {
			return refuse("fourSea team capacity reached")
		}
		if u.Created > 0 {
			if e.Config.Get("Item", rules.CreateItem) == nil {
				return refuse("fourSea create item missing")
			}
			if err = Spend(actor, rules.CreateItem, rules.CreateCount); err != nil {
				return nil, nil, err
			}
		}
		p.Next++
		team = &FourSeaTeam{ID: p.Next, Leader: actor.ID, Name: name, Members: map[int64]bool{actor.ID: true}, Applicants: map[int64]bool{}}
		p.Teams[team.ID] = team
		u.Team = team.ID
		u.Notify = nil
		u.Created++
		clear(actor.ID)
		out = map[string]any{"teamInfo": fourSeaTeamView(&p, team)}
	case "teamInfo":
		target := p.Teams[args.N("teamId")]
		if target == nil {
			return refuse("fourSea team not found")
		}
		out = map[string]any{"teamInfo": fourSeaTeamView(&p, target)}
	case "teamList":
		page, kind := args.N("page"), args.N("type")
		if page < 0 || page > 9007199254740991/rules.PageSize || kind < 0 || kind > 1 {
			return refuse("invalid fourSea team list")
		}
		ids := []int64{}
		for id, t := range p.Teams {
			if kind == 0 || p.Users[t.Leader].Server == u.Server {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for i := page * rules.PageSize; i < int64(len(ids)) && i < (page+1)*rules.PageSize; i++ {
			list = append(list, fourSeaTeamView(&p, p.Teams[ids[i]]))
		}
		out = map[string]any{"teamInfo": list}
	case "joinTeam":
		target := p.Teams[args.N("teamId")]
		if target == nil || !available(actor.ID) || len(target.Members) >= 4 || !cross(target, actor.ID) {
			return refuse("fourSea application unavailable")
		}
		if target.Applicants == nil {
			target.Applicants = map[int64]bool{}
		}
		if !target.Applicants[actor.ID] {
			count := int64(0)
			for _, t := range p.Teams {
				if t.Applicants[actor.ID] {
					count++
				}
			}
			if count >= rules.UserApplyLimit || int64(len(target.Applicants)) >= rules.ApplyLimit {
				return refuse("fourSea application limit")
			}
			target.Applicants[actor.ID] = true
			if target.AppliedAt == nil {
				target.AppliedAt = map[int64]int64{}
			}
			target.AppliedAt[actor.ID] = e.Sec() * 1000
			notice(target.Leader, 1350035, map[string]any{"type": int64(1), "userData": fourSeaTeamUserView(&p, actor.ID)})
		}
		out = map[string]any{}
	case "teamApplyCancel":
		target := p.Teams[args.N("teamId")]
		if target == nil || !target.Applicants[actor.ID] {
			return refuse("fourSea application missing")
		}
		delete(target.Applicants, actor.ID)
		delete(target.AppliedAt, actor.ID)
		notice(target.Leader, 1350035, map[string]any{"type": int64(2), "userData": fourSeaTeamUserView(&p, actor.ID)})
		out = map[string]any{}
	case "teamApplyAgree":
		id := args.N("playerId")
		if team == nil || team.Leader != actor.ID || !team.Applicants[id] || p.Users[id] == nil || !available(id) || len(team.Members) >= 4 || !cross(team, id) {
			return refuse("fourSea approval unavailable")
		}
		if Get(roles[p.Users[id].Account], Key(2004, 2066)) == 0 || !rules.Servers[p.Users[id].Server] {
			return refuse("fourSea applicant outside activity eligibility")
		}
		team.Members[id] = true
		p.Users[id].Team = team.ID
		p.Users[id].Notify = nil
		clear(id)
		out = map[string]any{"teamInfo": fourSeaTeamView(&p, team)}
		for member := range team.Members {
			notice(member, 1350036, map[string]any{"type": int64(3), "teamInfo": fourSeaTeamView(&p, team)})
		}
	case "teamApplyRefused":
		if team == nil || team.Leader != actor.ID {
			return refuse("fourSea leader required")
		}
		team.Applicants = map[int64]bool{}
		team.AppliedAt = nil
		out = map[string]any{"teamInfo": fourSeaTeamView(&p, team)}
	case "kickOutTeam":
		id := args.N("playerId")
		if team == nil || team.Leader != actor.ID || id == actor.ID || !team.Members[id] || e.Sec() >= rules.TeamEnd {
			return refuse("fourSea kick unavailable")
		}
		leave(id, 1)
		notice(team.Leader, 1350035, map[string]any{"type": int64(3), "userData": fourSeaTeamUserView(&p, id)})
		for member := range team.Members {
			notice(member, 1350036, map[string]any{"type": int64(3)})
		}
		out = map[string]any{}
	case "quitTeam":
		if team == nil || e.Sec() >= rules.TeamEnd {
			return refuse("fourSea team locked or missing")
		}
		if team.Leader == actor.ID {
			ids := []int64{}
			for id := range team.Members {
				ids = append(ids, id)
			}
			for _, id := range ids {
				leave(id, 2)
			}
			delete(p.Teams, team.ID)
		} else {
			leave(actor.ID, 2)
			notice(team.Leader, 1350035, map[string]any{"type": int64(3), "userData": fourSeaTeamUserView(&p, actor.ID)})
			for member := range team.Members {
				notice(member, 1350036, map[string]any{"type": int64(3)})
			}
		}
		out = map[string]any{}
	case "delTeamNotify":
		u.Notify = nil
		out = map[string]any{}
	default:
		return refuse("fourSea team operation unsupported")
	}
	for _, v := range p.Users {
		r := roles[v.Account]
		if v.Account == actor.Account {
			r = actor
		}
		r.Set(15125, v.Team)
		if v.Created > 0 {
			r.Set(12125, 1)
		}
	}
	if err = writePrivate(world, FourSeaTeamKey, p); err != nil {
		return nil, nil, err
	}
	return out, notices, nil
}
