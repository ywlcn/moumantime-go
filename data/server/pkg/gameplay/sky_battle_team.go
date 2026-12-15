package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode/utf8"
)

const SkyBattleActivityID int64 = 805
const skyBattleTeamKey = "sky-battle:teams:v1"

type SkyBattleMember struct {
	PlayerID       int64  `json:"playerId" msgpack:"playerId"`
	FormationPower int64  `json:"formationPower" msgpack:"formationPower"`
	Account        string `json:"account" msgpack:"-"`
}
type SkyBattleTeam struct {
	ID, Captain, Controller, Created int64
	Name                             string
	Members                          []SkyBattleMember
	Applicants                       []SkyBattleMember
	AttackOrder, DefendOrder         []int64
}
type SkyBattleTeams struct {
	Period, NextID int64
	Teams          map[int64]*SkyBattleTeam
	Membership     map[int64]int64
}

// Adapter must deliver fresh authoritative snapshots after commit, including
// an explicit teamId=0 to removed players. This is not itself a wire payload.
type SkyBattleTeamChange struct {
	Type, Target, Operator int64
	Accounts               map[int64]string
}

func (e *Engine) skyBattleTeams(shared *storage.Role) (*SkyBattleTeams, error) {
	w, err := readPrivate[*SkyBattleTeams](shared, skyBattleTeamKey)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if w == nil || w.Period != start {
		// IDs include the week to prevent an old request naming a new week's team.
		w = &SkyBattleTeams{Period: start, NextID: start * 1000, Teams: map[int64]*SkyBattleTeam{}, Membership: map[int64]int64{}}
	}
	return w, nil
}

// Server-owned weekly schedule, pending publication with matching customConfig.
// Day1 preview, day2 team formation, days3-4 points, day5 knockout, day6 results.
func (e *Engine) skyBattleSchedule() int64 {
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return 5
	}
	day := (e.Sec() - start) / 86400
	if day == 0 {
		return 1
	}
	if day == 1 {
		return 2
	}
	if day < 4 {
		return 3
	}
	if day == 4 {
		return 4
	}
	return 5
}
func skyBattleTeamView(t *SkyBattleTeam, applications bool) map[string]any {
	members, applicants := []any{}, []any{}
	memberView := func(m SkyBattleMember) any {
		return map[string]any{"playerId": m.PlayerID, "formationPower": m.FormationPower}
	}
	for _, m := range t.Members {
		members = append(members, memberView(m))
	}
	if applications {
		for _, m := range t.Applicants {
			applicants = append(applicants, memberView(m))
		}
	}
	return map[string]any{"teamId": t.ID, "teamName": t.Name, "captainId": t.Captain, "controllerId": t.Controller, "zoneId": int64(1), "createTime": t.Created, "members": members, "applyPlayers": applicants, "attackOrderList": skyBattleOrderSlots(t, t.AttackOrder), "defendOrderList": skyBattleOrderSlots(t, t.DefendOrder)}
}
func (e *Engine) skyBattleMember(actor *storage.Role) (SkyBattleMember, error) {
	formation, err := e.FormationBattleTeam(actor, 1)
	if err != nil {
		return SkyBattleMember{}, err
	}
	power := int64(0)
	for _, g := range formation.Giants {
		power += g.Power
	}
	if power <= 0 {
		return SkyBattleMember{}, Deny("sky battle formation has no power")
	}
	return SkyBattleMember{PlayerID: actor.ID, FormationPower: power, Account: actor.Account}, nil
}
func skyBattleFindMember(t *SkyBattleTeam, id int64) int {
	for i, m := range t.Members {
		if m.PlayerID == id {
			return i
		}
	}
	return -1
}

func (e *Engine) SkyBattleTeamCommand(shared, actor *storage.Role, op string, args gameconfig.Row) (any, *SkyBattleTeamChange, error) {
	if args.N("activityId") != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 {
		return nil, nil, Deny("sky battle locked")
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, nil, err
	}
	team := w.Teams[w.Membership[actor.ID]]
	save := func(out any, change *SkyBattleTeamChange) (any, *SkyBattleTeamChange, error) {
		return out, change, writePrivate(shared, skyBattleTeamKey, w)
	}
	switch op {
	case "enter":
		actor.Set(1329, SkyBattleActivityID)
		id := int64(0)
		if team != nil {
			id = team.ID
		}
		roomID, er := e.SkyBattleAssignedRoomID(shared, actor)
		if er != nil {
			return nil, nil, er
		}
		reports, er := e.SkyBattleReports(shared, actor, "battleReport", gameconfig.Row{"activityId": 805}, nil, false)
		if er != nil {
			return nil, nil, er
		}
		finished := e.skyBattlePointsFinished()
		if e.skyBattleFinalActive() {
			finished = e.skyBattleFinalFinished()
		}
		return save(map[string]any{"session": skyBattleEdition(w.Period), "battleRoomId": roomID, "teamId": id, "zoneId": int64(1), "formationIndex": int64(1), "stage": e.skyBattlePublicStage(), "finished": roomID > 0 && finished, "battleWindowSettleReady": roomID > 0 && finished, "unreadCount": reports.(map[string]any)["unreadCount"]}, nil)
	case "getTeamList":
		if z := args.N("zoneId"); z != 0 && z != 1 {
			return nil, nil, Deny("unknown sky battle zone")
		}
		ids := []int64{}
		for id := range w.Teams {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
		rows := []any{}
		for _, id := range ids {
			rows = append(rows, skyBattleTeamView(w.Teams[id], false))
		}
		return save(map[string]any{"teamList": rows}, nil)
	case "getTeamDetail", "searchTeam":
		t := w.Teams[args.N("teamId")]
		if t == nil {
			return nil, nil, Deny("sky battle team missing")
		}
		return save(map[string]any{"team": skyBattleTeamView(t, t.Captain == actor.ID), "knockoutRoomIds": []any{}}, nil)
	}
	if e.skyBattleSchedule() != 2 && !(op == "changeController" && e.skyBattleFightWindow()) {
		return nil, nil, Deny("sky battle team changes closed")
	}
	change := &SkyBattleTeamChange{Operator: actor.ID, Target: actor.ID, Accounts: map[int64]string{actor.ID: actor.Account}}
	track := func(t *SkyBattleTeam) {
		for _, m := range t.Members {
			change.Accounts[m.PlayerID] = m.Account
		}
	}
	switch op {
	case "createTeam":
		name, ok := args["teamName"].(string)
		name = strings.TrimSpace(name)
		if !ok || name == "" || utf8.RuneCountInString(name) > 24 || strings.ContainsAny(name, "\n\r\t") || team != nil || len(w.Teams) >= 1000 {
			return nil, nil, Deny("invalid sky battle team creation")
		}
		member, er := e.skyBattleMember(actor)
		if er != nil {
			return nil, nil, er
		}
		w.NextID++
		team = &SkyBattleTeam{ID: w.NextID, Captain: actor.ID, Controller: actor.ID, Created: e.Sec(), Name: name, Members: []SkyBattleMember{member}, Applicants: []SkyBattleMember{}}
		w.Teams[team.ID] = team
		w.Membership[actor.ID] = team.ID
		change.Type = 1
		for _, other := range w.Teams {
			removeSkyBattleApplication(other, actor.ID)
		}
		return save(map[string]any{"team": skyBattleTeamView(team, true)}, change)
	case "applyJoin":
		target := w.Teams[args.N("teamId")]
		if team != nil || target == nil || len(target.Members) >= 3 || len(target.Applicants) >= 100 {
			return nil, nil, Deny("sky battle application unavailable")
		}
		for _, m := range target.Applicants {
			if m.PlayerID == actor.ID {
				return nil, nil, Deny("already applied")
			}
		}
		member, er := e.skyBattleMember(actor)
		if er != nil {
			return nil, nil, er
		}
		target.Applicants = append(target.Applicants, member)
		track(target)
		change.Type = 6
		return save(true, change)
	case "agreeJoin":
		accept, ok := args["agree"].(bool)
		id := args.N("applyPlayerId")
		if !ok || team == nil || team.Captain != actor.ID {
			return nil, nil, Deny("sky battle captain required")
		}
		index := -1
		var member SkyBattleMember
		for i, m := range team.Applicants {
			if m.PlayerID == id {
				index = i
				member = m
				break
			}
		}
		if index < 0 {
			return nil, nil, Deny("application missing")
		}
		if accept && (len(team.Members) >= 3 || w.Membership[id] != 0) {
			return nil, nil, Deny("sky battle applicant unavailable")
		}
		track(team)
		change.Target = id
		change.Type = 6
		change.Accounts[id] = member.Account
		if accept {
			team.Members = append(team.Members, member)
			w.Membership[id] = team.ID
			change.Type = 5
			for _, other := range w.Teams {
				removeSkyBattleApplication(other, id)
			}
		} else {
			team.Applicants = append(team.Applicants[:index], team.Applicants[index+1:]...)
		}
		return save(true, change)
	case "quitTeam", "kickout":
		if team == nil {
			return nil, nil, Deny("sky battle membership missing")
		}
		id := actor.ID
		if op == "kickout" {
			id = args.N("targetPlayerId")
			if actor.ID != team.Captain || id == actor.ID {
				return nil, nil, Deny("invalid sky battle kick")
			}
		}
		index := skyBattleFindMember(team, id)
		if index < 0 {
			return nil, nil, Deny("sky battle member missing")
		}
		track(team)
		team.Members = append(team.Members[:index], team.Members[index+1:]...)
		delete(w.Membership, id)
		change.Target = id
		change.Type = 3
		if op == "quitTeam" {
			change.Type = 2
		}
		if len(team.Members) == 0 {
			delete(w.Teams, team.ID)
		} else {
			if team.Captain == id {
				team.Captain = team.Members[0].PlayerID
			}
			if team.Controller == id {
				team.Controller = team.Captain
			}
		}
		return save(true, change)
	case "transferCaptain", "changeController":
		id := args.N("targetPlayerId")
		if team == nil || skyBattleFindMember(team, id) < 0 {
			return nil, nil, Deny("sky battle target missing")
		}
		track(team)
		change.Target = id
		if op == "transferCaptain" {
			if actor.ID != team.Captain || id == team.Captain {
				return nil, nil, Deny("invalid sky battle captain transfer")
			}
			team.Captain = id
			team.Controller = id
			change.Type = 7
		} else {
			if (actor.ID != team.Captain && actor.ID != team.Controller) || id == team.Controller {
				return nil, nil, Deny("invalid sky battle controller change")
			}
			team.Controller = id
			if er := e.skyBattleControllerActive(shared, team.ID); er != nil {
				return nil, nil, er
			}
			change.Type = 8
		}
		return save(true, change)
	default:
		return nil, nil, Deny(fmt.Sprintf("unsupported sky battle team operation %s", op))
	}
}
func removeSkyBattleApplication(t *SkyBattleTeam, id int64) {
	for i, m := range t.Applicants {
		if m.PlayerID == id {
			t.Applicants = append(t.Applicants[:i], t.Applicants[i+1:]...)
			return
		}
	}
}
