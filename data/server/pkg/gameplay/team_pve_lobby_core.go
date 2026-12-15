package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (e *Engine) teamPvePersonal(r *storage.Role) (TeamPveFightTeam, error) {
	out := TeamPveFightTeam{GiantList: []TeamPveGiant{}, PetList: []TeamPvePet{}, PloyList: []TeamPvePloy{}, CarTid: Get(r, 2098)}
	if e.Config.Get("Car", out.CarTid) == nil || Get(r, Key(1098, out.CarTid)) == 0 {
		out.CarTid = 0
	}
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		g, err := e.combatGiant(r, id, int64(len(out.GiantList)+1))
		if err != nil {
			return out, err
		}
		power := Get(r, Key(52099, id))
		if power < 0 || out.Power > 9007199254740991-power {
			return out, Deny("team pve power overflow")
		}
		out.Power += power
		out.GiantList = append(out.GiantList, TeamPveGiant{PlayerID: r.ID, Tid: id, Level: Get(r, Key(2022, id)), Star: Get(r, Key(8022, id)), SkinTid: g.Skin, HP: g.HP, Atk: g.Attack, Power: power, Armour: Get(r, Key(87099, id)), FirePower: Get(r, Key(86099, id)), Leadership: Get(r, Key(7099, id))})
	}
	// Candidates retain the actual owning member's development.
	for _, row := range e.Config.Tables["Pet"] {
		id := row.N("tid")
		if Get(r, Key(1071, id)) > 0 {
			out.PetList = append(out.PetList, TeamPvePet{PlayerID: r.ID, PetTid: id, Level: Get(r, Key(2071, id)), Star: Get(r, Key(3071, id)), EvolveLv: Get(r, Key(33071, id)), RiseLv: Get(r, Key(32071, id))})
		}
	}
	p, err := ployRead(r)
	if err != nil {
		return out, err
	}
	for id, levels := range p {
		if (!e.ployNormal(id) && e.ployMythType(id) != 1) || e.Config.Get("Ploy", id).N("childType") > 3 {
			continue
		}
		maxLv := int64(0)
		for lv, n := range levels {
			if n > 0 {
				maxLv = max(maxLv, lv)
			}
		}
		if maxLv > 0 {
			out.PloyList = append(out.PloyList, TeamPvePloy{PlayerID: r.ID, PloyTid: id, Level: maxLv})
		}
	}
	sort.Slice(out.PloyList, func(i, j int) bool { return out.PloyList[i].PloyTid < out.PloyList[j].PloyTid })
	r.Set(8301, out.Power)
	return out, nil
}
func (e *Engine) teamPveMember(r *storage.Role, old *TeamPveMember) (TeamPveMember, error) {
	formation, err := e.teamPvePersonal(r)
	if err != nil {
		return TeamPveMember{}, err
	}
	out := TeamPveMember{PlayerID: r.ID, ServerID: Get(r, 1061), State: 0, Power: formation.Power, Storey: Get(r, 6301), ChallengeCount: Get(r, 4301), FightTeam: formation}
	if old != nil {
		out.State = old.State
	} else if Get(r, 20301) > 0 {
		out.State = 1
	}
	return out, nil
}
func teamPveMemberIndex(t *teamPveRecord, id int64) int {
	for i, m := range t.Team.Teammate {
		if m.PlayerID == id {
			return i
		}
	}
	return -1
}
func (e *Engine) teamPveRefresh(team *teamPveRecord, roles map[string]*storage.Role) error {
	for i, old := range team.Team.Teammate {
		r := roles[team.Accounts[old.PlayerID]]
		if r == nil {
			return ErrTeamPveParticipants
		}
		if r.ID != old.PlayerID {
			return Deny("team pve member ownership mismatch")
		}
		m, err := e.teamPveMember(r, &old)
		if err != nil {
			return err
		}
		team.Team.Teammate[i] = m
	}
	return nil
}
func (e *Engine) teamPveView(team *teamPveRecord, viewer int64) *TeamPveTeam {
	if team == nil {
		return nil
	}
	out := team.Team
	out.HasApplied = team.Applications[viewer].PlayerID == viewer
	return &out
}
func (e *Engine) TeamPveLobbyView(shared, r *storage.Role) (*TeamPveTeam, error) {
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	team := l.Teams[l.Membership[r.ID]]
	if team != nil && team.Accounts[r.ID] != r.Account {
		return nil, Deny("team pve membership ownership mismatch")
	}
	return e.teamPveView(team, r.ID), nil
}

func (e *Engine) RefreshTeamPveLobbyPush(actor, shared *storage.Role, queued *TeamPveLobbyPush) (*TeamPveLobbyPush, error) {
	if queued == nil || queued.World != shared.Account {
		return nil, Deny("team pve notification world mismatch")
	}
	team, err := e.TeamPveLobbyView(shared, actor)
	if err != nil {
		return nil, err
	}
	return &TeamPveLobbyPush{World: queued.World, Team: team, SyncType: queued.SyncType}, nil
}
func (e *Engine) teamPveProject(l *teamPveLobby, roles map[string]*storage.Role) {
	for account, r := range roles {
		if strings.HasPrefix(account, "\x00") {
			continue
		}
		e.TeamPveDaily(r)
		team := l.Teams[l.Membership[r.ID]]
		id := int64(0)
		captain := false
		if team != nil {
			id = team.Team.TeamID
			captain = team.Team.Captain == r.ID
		}
		if Get(r, 1301) != id {
			state(r)["teamPve:membershipRevision"]++
			r.Set(2301, e.Sec()*1000)
		}
		r.Set(1301, id)
		r.Set(24301, id > 0)
		r.Set(22301, captain)
	}
}
func (e *Engine) TeamPveLobbyCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if actor.ID <= 0 || actor.Account == "" || strings.HasPrefix(actor.Account, "\x00") {
		return nil, Deny("invalid team pve actor")
	}
	if Get(actor, Key(2004, 6015)) == 0 {
		return nil, Deny("team pve locked")
	}
	e.TeamPveDaily(actor)
	if op == "difficultyConfig" {
		days := map[int64]int64{}
		for _, row := range e.Config.Tables["TeamPveDifficulty"] {
			days[row.N("tid")] = 0
		}
		if len(days) == 0 {
			return nil, Deny("team pve difficulty configuration unavailable")
		}
		return map[string]any{"difficultyConfig": days}, nil
	}
	if Get(actor, 3301) == 0 {
		return nil, Deny("team pve difficulty not eligible")
	}
	if op == "difficulty" {
		return map[string]any{"difficulty": Get(actor, 3301)}, nil
	}
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	own := l.Teams[l.Membership[actor.ID]]
	if own != nil && own.Accounts[actor.ID] != actor.Account {
		return nil, Deny("team pve membership ownership mismatch")
	}
	// Keep the finished snapshot for the result UI until a member explicitly
	// prepares, changes the formation, or leaves the completed challenge.
	if own != nil && own.Combat != nil && own.Combat.Finished {
		switch op {
		case "teamReady", "teamUnready", "teamAutoReady", "teamLeave", "teamKick", "teamTransfer", "teamDissolve", "embattle", "teamLock":
			own.Team.TeamState = 0
			own.Combat = nil
			for i := range own.Team.Teammate {
				own.Team.Teammate[i].State = 0
			}
		}
	}
	if own != nil && own.Team.TeamState == 0 {
		if err := e.teamPveRefresh(own, roles); err != nil {
			return nil, err
		}
	}
	_, stage := e.teamPveWeek()
	query := op == "fightReport" || op == "teamMy" || op == "teamList" || op == "teamQuery" || op == "teamFilter" || op == "teamApplyList"
	if !query && stage != 1 {
		return nil, Deny("team pve challenge period closed")
	}
	captain := func() error {
		if own == nil || own.Team.Captain != actor.ID {
			return Deny("team pve captain required")
		}
		if own.Team.TeamState != 0 {
			return Deny("team pve lobby is locked")
		}
		return nil
	}
	beforeStorey := int64(0)
	if own != nil {
		beforeStorey = own.Team.Storey
	}
	var result any = map[string]any{}
	switch op {
	case "sweep", "buffList", "buffCountdown", "buffVote", "teamLock", "battle", "fightReport", "teamStepOut", "teamComeBack", "teamTakeOver":
		var err error
		result, err = e.teamPveCombatCommand(own, actor, roles, op, args)
		if err != nil {
			return nil, err
		}
	case "embattle":
		if err := captain(); err != nil {
			return nil, err
		}
		input, ok := args["formation"].(TeamPveFormationInput)
		if !ok {
			return nil, Deny("invalid team pve formation input")
		}
		formation, err := e.teamPveBuildFormation(own, input, roles)
		if err != nil {
			return nil, err
		}
		own.Team.FightTeam = formation
		own.Team.OpTime = e.Sec() * 1000
	case "teamMy":
		personal, err := e.teamPvePersonal(actor)
		if err != nil {
			return nil, err
		}
		result = map[string]any{"team": e.teamPveView(own, actor.ID), "fightTeam": personal}
	case "teamList":
		ids := []int64{}
		for id, t := range l.Teams {
			if t.Team.ServerID == Get(actor, 1061) && t.Team.Difficulty == Get(actor, 3301) && t.Team.TeamState == 0 && len(t.Team.Teammate) < 3 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) > 100 {
			ids = ids[:100]
		}
		list := []*TeamPveTeam{}
		for _, id := range ids {
			list = append(list, e.teamPveView(l.Teams[id], actor.ID))
		}
		result = map[string]any{"teamList": list}
	case "teamQuery", "teamFilter":
		t := l.Teams[args.N("teamId")]
		if t == nil || t.Team.ServerID != Get(actor, 1061) {
			return nil, Deny("team pve team not found")
		}
		if op == "teamFilter" {
			if args.N("serverId") != Get(actor, 1061) {
				return nil, Deny("cross-server team pve unavailable")
			}
			status := int64(0)
			if t.Team.Difficulty != Get(actor, 3301) {
				status = 3
			} else if t.Applications[actor.ID].PlayerID == actor.ID {
				status = 1
			} else if t.Team.TeamState != 0 || len(t.Team.Teammate) >= 3 {
				status = 2
			}
			result = map[string]any{"state": status}
		} else {
			if t.Team.Difficulty != Get(actor, 3301) {
				return nil, Deny("team pve difficulty mismatch")
			}
			result = map[string]any{"team": e.teamPveView(t, actor.ID)}
		}
	case "teamCreate":
		if own != nil {
			return nil, Deny("already in a team pve team")
		}
		name, ok := args["teamName"].(string)
		if !ok || !utf8.ValidString(name) || strings.TrimSpace(name) != name || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 16 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, Deny("invalid team pve name")
		}
		if l.NextID < 0 || l.NextID >= 9007199254740990 || len(l.Teams) >= 10000 || l.Teams[l.NextID+1] != nil {
			return nil, Deny("team pve lobby capacity")
		}
		l.NextID++
		if l.NextID < 1 {
			l.NextID = 1
		}
		m, err := e.teamPveMember(actor, nil)
		if err != nil {
			return nil, err
		}
		m.State = 1
		own = &teamPveRecord{Team: TeamPveTeam{TeamID: l.NextID, TeamName: name, Captain: actor.ID, Difficulty: Get(actor, 3301), ServerID: Get(actor, 1061), OpTime: e.Sec() * 1000, Teammate: []TeamPveMember{m}}, Accounts: map[int64]string{actor.ID: actor.Account}, Applications: map[int64]TeamPveApplication{}, ApplicantAccounts: map[int64]string{}}
		l.Teams[l.NextID] = own
		l.Membership[actor.ID] = l.NextID
		result = map[string]any{"team": e.teamPveView(own, actor.ID)}
	case "teamJoin":
		if own != nil {
			return nil, Deny("already in a team pve team")
		}
		t := l.Teams[args.N("teamId")]
		if t == nil || t.Team.ServerID != Get(actor, 1061) || t.Team.Difficulty != Get(actor, 3301) || t.Team.TeamState != 0 || len(t.Team.Teammate) >= 3 {
			return nil, Deny("team pve application unavailable")
		}
		if t.Applications == nil {
			t.Applications = map[int64]TeamPveApplication{}
		}
		if t.ApplicantAccounts == nil {
			t.ApplicantAccounts = map[int64]string{}
		}
		for id := range t.Applications {
			if l.Membership[id] != 0 {
				delete(t.Applications, id)
				delete(t.ApplicantAccounts, id)
			}
		}
		if _, exists := t.Applications[actor.ID]; !exists {
			if len(t.Applications) >= int(e.Config.Constants.N("TEAM_PVE_APPLY_NUM")) {
				return nil, Deny("team pve application list full")
			}
			m, err := e.teamPveMember(actor, nil)
			if err != nil {
				return nil, err
			}
			t.Applications[actor.ID] = TeamPveApplication{PlayerID: actor.ID, Power: m.Power, AppliedTime: e.Sec() * 1000}
			t.ApplicantAccounts[actor.ID] = actor.Account
		}
	case "teamApplyList":
		if err := captain(); err != nil {
			return nil, err
		}
		list := []TeamPveApplication{}
		for id, a := range own.Applications {
			if l.Membership[id] == 0 {
				list = append(list, a)
			}
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].AppliedTime == list[j].AppliedTime {
				return list[i].PlayerID < list[j].PlayerID
			}
			return list[i].AppliedTime < list[j].AppliedTime
		})
		result = map[string]any{"appliedList": list}
	case "teamApplyReject":
		if err := captain(); err != nil {
			return nil, err
		}
		own.Applications = map[int64]TeamPveApplication{}
		own.ApplicantAccounts = map[int64]string{}
	case "teamApplyPermit":
		if err := captain(); err != nil {
			return nil, err
		}
		id := args.N("playerId")
		app, ok := own.Applications[id]
		target := roles[own.ApplicantAccounts[id]]
		if !ok || app.PlayerID != id || target == nil || target.ID != id || Get(target, Key(2004, 6015)) == 0 || l.Membership[id] != 0 || len(own.Team.Teammate) >= 3 {
			return nil, Deny("team pve applicant unavailable")
		}
		e.TeamPveDaily(target)
		if Get(target, 3301) != own.Team.Difficulty || Get(target, 1061) != own.Team.ServerID {
			return nil, Deny("team pve applicant scope changed")
		}
		m, err := e.teamPveMember(target, nil)
		if err != nil {
			return nil, err
		}
		own.Team.Teammate = append(own.Team.Teammate, m)
		own.Accounts[id] = target.Account
		l.Membership[id] = own.Team.TeamID
		delete(own.Applications, id)
		delete(own.ApplicantAccounts, id)
		own.Team.OpTime = e.Sec() * 1000
	case "teamReady", "teamUnready", "teamAutoReady":
		if own == nil || own.Team.TeamState != 0 {
			return nil, Deny("team pve lobby membership required")
		}
		index := teamPveMemberIndex(own, actor.ID)
		if index < 0 {
			return nil, Deny("team pve member missing")
		}
		ready := op == "teamReady"
		if op == "teamAutoReady" {
			ready = Get(actor, 20301) == 0
			actor.Set(20301, ready)
		}
		if ready && Get(actor, 4301) >= e.Config.Constants.N("TEAM_PVE_BATTLE_NUM") {
			return nil, Deny("team pve challenge attempts exhausted")
		}
		if ready {
			own.Team.Teammate[index].State = 1
		} else {
			own.Team.Teammate[index].State = 0
		}
	case "teamTransfer":
		if err := captain(); err != nil {
			return nil, err
		}
		id := args.N("playerId")
		index := teamPveMemberIndex(own, id)
		if index < 0 || id == actor.ID || own.Team.Teammate[index].State == 5 {
			return nil, Deny("team pve successor unavailable")
		}
		own.Team.Captain = id
		if own.Team.FightTeam != nil {
			own.Team.FightTeam.CarTid = 0
		}
		own.Team.OpTime = e.Sec() * 1000
	case "teamLeave", "teamKick":
		if own == nil || own.Team.TeamState != 0 {
			return nil, Deny("team pve lobby membership required")
		}
		id := actor.ID
		if op == "teamKick" {
			if err := captain(); err != nil {
				return nil, err
			}
			id = args.N("playerId")
			if id == actor.ID {
				return nil, Deny("cannot kick team pve captain")
			}
		}
		index := teamPveMemberIndex(own, id)
		if index < 0 {
			return nil, Deny("team pve member not found")
		}
		own.Team.Teammate = append(own.Team.Teammate[:index], own.Team.Teammate[index+1:]...)
		delete(own.Accounts, id)
		delete(l.Membership, id)
		if len(own.Team.Teammate) == 0 {
			delete(l.Teams, own.Team.TeamID)
		} else if own.Team.Captain == id {
			own.Team.Captain = own.Team.Teammate[0].PlayerID
			if own.Team.FightTeam != nil {
				own.Team.FightTeam.CarTid = 0
			}
			own.Team.OpTime = e.Sec() * 1000
		}
	case "teamDissolve":
		if err := captain(); err != nil {
			return nil, err
		}
		if len(own.Team.Teammate) != 1 {
			return nil, Deny("team pve teammates must leave before dissolution")
		}
		delete(l.Membership, actor.ID)
		delete(l.Teams, own.Team.TeamID)
	default:
		return nil, Deny(fmt.Sprintf("team pve lobby operation unavailable: %s", op))
	}
	if own == nil || own.Team.TeamState == 0 {
		if err := e.teamPvePruneFormation(own); err != nil {
			return nil, err
		}
	}
	if op == "battle" && own != nil && own.Team.Storey > beforeStorey {
		e.teamPveRecordScore(&l, own)
	}
	e.teamPveProject(&l, roles)
	return result, writePrivate(shared, TeamPveLobbyKey, l)
}
