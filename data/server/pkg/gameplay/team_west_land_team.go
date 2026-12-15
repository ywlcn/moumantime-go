package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

const TeamWestLandWorldKey = "teamWestLand:explore:867"

// Rules must come from a verified server-owned activity detail. There are no
// fallback prices, limits or production schedules when that detail is absent.
type TeamWestLandTeamRules struct {
	TeamWestLandMarkRules
	NameLimit, CreateItem, CreateCost, ApplyLimit, UserApplyLimit, JoinCD, PageSize int64
}

func (r TeamWestLandTeamRules) valid() bool {
	return r.Begin > 0 && r.End > r.Begin && r.End < 9007199254740 && r.NameLimit > 0 && r.NameLimit <= 100 && r.CreateItem > 0 && r.CreateCost >= 0 && r.CreateCost <= 9007199254740991 && r.ApplyLimit > 0 && r.ApplyLimit <= 1000 && r.UserApplyLimit > 0 && r.UserApplyLimit <= 1000 && r.JoinCD >= 0 && r.JoinCD <= r.End-r.Begin && r.PageSize > 0 && r.PageSize <= 100
}

type TeamWestLandUser struct {
	Account                                         string
	Team, Created, LeaveUntil, Score, Server, Union int64
	Name                                            string
}

// Team state, applications and membership share the same authoritative world.
// Call in TransactionMany(world, actor). No peer asset writes occur here.
func (e *Engine) TeamWestLandTeamCommand(world, actor *storage.Role, rules TeamWestLandTeamRules, op string, args gameconfig.Row) (any, error) {
	if !rules.valid() || actor.ID <= 0 || actor.Account == "" || args.N("activityId") != TeamWestLandActivityID || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand team unavailable")
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != rules.Begin {
		next := max(p.NextTeam, rules.Begin*1000)
		for id := range p.Teams {
			next = max(next, id)
		}
		p = TeamWestLandExploreState{Begin: rules.Begin, NextTeam: next}
	}
	if p.Teams == nil {
		p.Teams = map[int64]*TeamWestLandExploreTeam{}
	}
	if p.Users == nil {
		p.Users = map[int64]*TeamWestLandUser{}
	}
	if p.NextTeam < rules.Begin*1000 {
		p.NextTeam = rules.Begin * 1000
	}
	u := p.Users[actor.ID]
	if u == nil {
		u = &TeamWestLandUser{Account: actor.Account}
		p.Users[actor.ID] = u
	}
	if u.Account != actor.Account {
		return nil, Deny("teamWestLand actor ownership")
	}
	// A migrated exploration-only record must never be silently detached.
	var membership int64
	for id, team := range p.Teams {
		if team == nil {
			return nil, Deny("teamWestLand invalid stored team")
		}
		if team != nil && team.Members[actor.ID] != "" {
			if team.Members[actor.ID] != actor.Account || membership != 0 {
				return nil, Deny("teamWestLand inconsistent membership")
			}
			membership = id
		}
	}
	if membership != u.Team {
		return nil, Deny("teamWestLand membership migration required")
	}
	u.Name, _ = actor.Attributes["7001"].(string)
	u.Server = Get(actor, 1061)
	u.Union = Get(actor, 1052)
	save := func(data any) (any, error) {
		if er := writePrivate(world, TeamWestLandWorldKey, p); er != nil {
			return nil, er
		}
		return data, nil
	}
	team := p.Teams[u.Team]
	view := func(t *TeamWestLandExploreTeam) any { return teamWestLandTeamView(&p, t) }
	user := func(id int64) map[string]any { return teamWestLandUserView(&p, id) }
	clearApplications := func(id int64) {
		for _, t := range p.Teams {
			delete(t.Applicants, id)
		}
	}
	noScore := func(t *TeamWestLandExploreTeam) bool {
		if t == nil || t.TotalScore > 0 {
			return false
		}
		for id := range t.Members {
			if p.Users[id] == nil || p.Users[id].Score > 0 {
				return false
			}
		}
		return true
	}
	remove := func(id int64) {
		delete(team.Members, id)
		x := p.Users[id]
		x.Team = 0
		x.LeaveUntil = (e.Sec() + rules.JoinCD) * 1000
		clearApplications(id)
	}
	switch op {
	case "enter":
		return save(map[string]any{"userData": user(actor.ID), "teamData": view(team), "gifts": []any{}})
	case "teamCreate":
		name, ok := args["teamName"].(string)
		if !ok || strings.TrimSpace(name) == "" || int64(len(utf16.Encode([]rune(name)))) > rules.NameLimit || strings.IndexFunc(name, unicode.IsControl) >= 0 || u.Team != 0 || u.LeaveUntil > e.Sec()*1000 {
			return nil, Deny("invalid teamWestLand creation")
		}
		if u.Created < 0 || u.Created >= 9007199254740991 || p.NextTeam >= 9007199254740991 {
			return nil, Deny("teamWestLand creation counter overflow")
		}
		if u.Created > 0 {
			if e.Config.Get("Item", rules.CreateItem) == nil {
				return nil, Deny("teamWestLand creation item missing")
			}
			if err = Spend(actor, rules.CreateItem, rules.CreateCost); err != nil {
				return nil, err
			}
		}
		p.NextTeam++
		if p.NextTeam > 9007199254740991 {
			return nil, Deny("teamWestLand team ID overflow")
		}
		team = &TeamWestLandExploreTeam{Number: p.NextTeam, Leader: actor.ID, Created: e.Sec() * 1000, Name: name, Members: map[int64]string{actor.ID: actor.Account}, Applicants: map[int64]string{}, Points: map[int64]gameconfig.Row{}}
		// The first chapter is not guessed from a static art table. Exploration
		// bootstrap must supply it from a verified chapter config before entering.
		p.Teams[team.Number] = team
		u.Team = team.Number
		u.Created++
		clearApplications(actor.ID)
		return save(map[string]any{"teamData": view(team), "createTeamTimes": u.Created})
	case "teamList":
		page := args.N("page")
		if page < 0 || page > 9007199254740991/rules.PageSize {
			return nil, Deny("invalid teamWestLand page")
		}
		ids := []int64{}
		applied := []int64{}
		for id, t := range p.Teams {
			if t.Applicants[actor.ID] == actor.Account {
				applied = append(applied, id)
			}
			leader := p.Users[t.Leader]
			if leader == nil {
				continue
			}
			if args.B("filterSameServer") && leader.Server != u.Server {
				continue
			}
			if args.B("filterSameUnion") && (u.Union == 0 || leader.Union != u.Union) {
				continue
			}
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		sort.Slice(applied, func(i, j int) bool { return applied[i] < applied[j] })
		list := []any{}
		start := page * rules.PageSize
		for i := start; i < int64(len(ids)) && i < start+rules.PageSize; i++ {
			list = append(list, view(p.Teams[ids[i]]))
		}
		return save(map[string]any{"teamList": list, "appliedTeamNos": applied, "totalCount": len(ids), "page": page})
	case "teamSearch", "teamDetail":
		t := p.Teams[args.N("teamNo")]
		if t == nil {
			return nil, Deny("teamWestLand team not found")
		}
		return save(map[string]any{"teamData": view(t)})
	case "teamApply":
		target := p.Teams[args.N("teamNo")]
		if u.Team != 0 || u.LeaveUntil > e.Sec()*1000 || target == nil || len(target.Members) >= 2 {
			return nil, Deny("teamWestLand application unavailable")
		}
		if target.Applicants == nil {
			target.Applicants = map[int64]string{}
		}
		if target.Applicants[actor.ID] == actor.Account {
			return save(map[string]any{})
		}
		count := int64(0)
		for _, t := range p.Teams {
			if t.Applicants[actor.ID] == actor.Account {
				count++
			}
		}
		if count >= rules.UserApplyLimit || int64(len(target.Applicants)) >= rules.ApplyLimit {
			return nil, Deny("teamWestLand application limit")
		}
		target.Applicants[actor.ID] = actor.Account
		return save(map[string]any{})
	case "teamCancelApply":
		target := p.Teams[args.N("teamNo")]
		if target == nil || target.Applicants[actor.ID] != actor.Account {
			return nil, Deny("teamWestLand application missing")
		}
		delete(target.Applicants, actor.ID)
		return save(map[string]any{})
	case "teamApplyList":
		if team == nil || team.Leader != actor.ID {
			return nil, Deny("teamWestLand leader required")
		}
		list := []any{}
		ids := []int64{}
		for id := range team.Applicants {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			list = append(list, user(id))
		}
		return save(map[string]any{"applyList": list})
	case "teamApplyVerify":
		if team == nil || team.Leader != actor.ID || team.Number != args.N("teamNo") {
			return nil, Deny("teamWestLand leader required")
		}
		ids, ok := args["userIds"].([]int64)
		approved, bok := args["approved"].(bool)
		if !ok || !bok || len(ids) == 0 || int64(len(ids)) > rules.ApplyLimit {
			return nil, Deny("invalid teamWestLand application list")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			x := p.Users[id]
			if seen[id] || x == nil || team.Applicants[id] != x.Account || x.Team != 0 || x.LeaveUntil > e.Sec()*1000 {
				return nil, Deny("stale teamWestLand application")
			}
			seen[id] = true
		}
		if approved && len(team.Members)+len(ids) > 2 {
			return nil, Deny("teamWestLand team full")
		}
		for _, id := range ids {
			delete(team.Applicants, id)
			if approved {
				team.Members[id] = p.Users[id].Account
				p.Users[id].Team = team.Number
				clearApplications(id)
			}
		}
		return save(map[string]any{"teamData": view(team)})
	case "teamKickOut":
		id := args.N("userId")
		if team == nil || team.Leader != actor.ID || id == actor.ID || team.Members[id] == "" || !noScore(team) {
			return nil, Deny("teamWestLand kick unavailable")
		}
		remove(id)
		return save(map[string]any{"teamData": view(team)})
	case "teamLeave":
		if team == nil || team.Leader == actor.ID || !noScore(team) {
			return nil, Deny("teamWestLand leave unavailable")
		}
		remove(actor.ID)
		return save(map[string]any{"userData": user(actor.ID)})
	case "teamDissolve":
		if team == nil || team.Leader != actor.ID || !noScore(team) {
			return nil, Deny("teamWestLand dissolve unavailable")
		}
		for id := range team.Members {
			remove(id)
		}
		delete(p.Teams, team.Number)
		return save(map[string]any{"userData": user(actor.ID)})
	default:
		return nil, Deny("unsupported teamWestLand team operation")
	}
}

func teamWestLandUserView(p *TeamWestLandExploreState, id int64) map[string]any {
	u := p.Users[id]
	if u == nil {
		return nil
	}
	role := int64(0)
	if team := p.Teams[u.Team]; team != nil {
		role = 2
		if team.Leader == id {
			role = 1
		}
	}
	return map[string]any{"userId": id, "nickName": u.Name, "name": u.Name, "serverId": u.Server, "unionId": u.Union, "teamNo": u.Team, "teamRole": role, "score": u.Score, "createTeamTimes": u.Created, "leaveTeamCdEndTime": u.LeaveUntil}
}
func teamWestLandTeamView(p *TeamWestLandExploreState, t *TeamWestLandExploreTeam) any {
	if t == nil {
		return nil
	}
	members := []any{}
	ids := []int64{}
	for id := range t.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if ids[i] == t.Leader {
			return true
		}
		if ids[j] == t.Leader {
			return false
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		members = append(members, teamWestLandUserView(p, id))
	}
	passed, progress := int64(0), int64(0)
	for _, chapter := range t.Chapters {
		if westLandDone(chapter) {
			passed++
		}
	}
	if chapter := t.Chapters[t.CurrentChapter]; chapter != nil && len(chapter.Points) > 0 {
		done := int64(0)
		for _, point := range chapter.Points {
			if point.N("status") >= 4 {
				done++
			}
		}
		progress = done * 1000 / int64(len(chapter.Points))
	}
	return map[string]any{"teamNo": t.Number, "teamName": t.Name, "leaderId": t.Leader, "members": members, "memberNum": len(members), "chapterId": t.CurrentChapter, "totalScore": t.TotalScore, "rank": int64(0), "passedChapterNum": passed, "progressPermillage": progress, "createTime": t.Created}
}

// Team rules parser consumes original activity params only; it never fills
// unknown economic values from defaults. Rules are not client request fields.
func TeamWestLandParseTeamRules(begin, end int64, params map[string]string) (TeamWestLandTeamRules, error) {
	r := TeamWestLandTeamRules{TeamWestLandMarkRules: TeamWestLandMarkRules{Begin: begin, End: end}}
	for key, dst := range map[string]*int64{"TEAM_WEST_LAND_NAME_LENGTH_LIMIT": &r.NameLimit, "TEAM_WEST_LAND_APPLY_MAX_LIMIT": &r.ApplyLimit, "TEAM_WEST_LAND_USER_APPLY_MAX_LIMIT": &r.UserApplyLimit, "TEAM_WEST_LAND_JOIN_CD": &r.JoinCD, "TEAM_WEST_LAND_TEAM_LIST_PAGE_SIZE": &r.PageSize} {
		var extra string
		if n, _ := fmt.Sscan(params[key], dst, &extra); n != 1 {
			return r, Deny("missing or invalid teamWestLand parameter: " + key)
		}
	}
	pair := strings.Split(params["TEAM_WEST_LAND_CREATE_NEED_INGOTS"], "=")
	if len(pair) != 2 {
		return r, Deny("missing teamWestLand create price")
	}
	for i, dst := range []*int64{&r.CreateItem, &r.CreateCost} {
		var extra string
		if n, _ := fmt.Sscan(pair[i], dst, &extra); n != 1 {
			return r, Deny("invalid teamWestLand create price")
		}
	}
	if !r.valid() {
		return r, Deny("invalid teamWestLand team rules")
	}
	return r, nil
}
