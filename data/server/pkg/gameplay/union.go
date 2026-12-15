package gameplay

import (
	"errors"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

var ErrUnionParticipants = errors.New("union participants changed")

type UnionMember struct {
	ID      int64
	Account string
	Job     int64
	Joined  int64
}
type UnionData struct {
	WarCommand *WarCommandState
	ServerID   int64 `json:"serverId,omitempty"`

	ID, Level, Exp, Flag, Leader, Created, Day, BuildValue, DailyExp, RequireAge int64
	Name, Notice, Declare                                                        string
	RandomJoin, NeedAge                                                          bool
	Members                                                                      map[int64]UnionMember
	Applications                                                                 map[int64]UnionMember
	Builders                                                                     []int64
	WallMile                                                                     int64
	WallBuilders                                                                 []int64
	WallContributions                                                            map[int64]int64
	Bargain                                                                      *UnionBargain
	BargainDay                                                                   int64
	AidRequests                                                                  map[string]*UnionAid
	Transfers                                                                    map[int64]UnionTransfer
	Boss                                                                         *UnionBossState
	BossWeek, BossWeekDamage                                                     int64
}
type UnionRegistry struct {
	NextID int64
	Guilds map[int64]*UnionData
}

func ReadUnions(shared *storage.Role) (*UnionRegistry, error) {
	u, err := readPrivate[*UnionRegistry](shared, "unions")
	if u == nil {
		u = &UnionRegistry{NextID: 1000000, Guilds: map[int64]*UnionData{}}
	}
	if u.Guilds == nil {
		u.Guilds = map[int64]*UnionData{}
	}
	return u, err
}

func (u *UnionRegistry) ForRole(id int64) *UnionData {
	for _, g := range u.Guilds {
		if _, ok := g.Members[id]; ok {
			return g
		}
	}
	return nil
}

func UnionParticipants(shared *storage.Role, actorID, targetGuild, targetRole int64) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	accounts := map[string]bool{}
	for _, g := range []*UnionData{u.ForRole(actorID), u.Guilds[targetGuild], u.ForRole(targetRole)} {
		if g != nil {
			for _, member := range g.Members {
				accounts[member.Account] = true
			}
			if member, ok := g.Applications[targetRole]; ok {
				accounts[member.Account] = true
			}
		}
	}
	out := []string{}
	for account := range accounts {
		out = append(out, account)
	}
	sort.Strings(out)
	return out, nil
}

func unionText(text string, minimum, maximum int) bool {
	n := len(utf16.Encode([]rune(text)))
	if n < minimum || n > maximum || strings.TrimSpace(text) != text {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) || strings.ContainsRune("<>[]", r) {
			return false
		}
	}
	return true
}

func (e *Engine) projectUnion(r *storage.Role, g *UnionData) {
	e.projectWarCommand(r, g)
	e.projectUnionBoss(r, g)
	e.projectUnionBargain(r, g)
	e.projectUnionAid(r, g)
	if g != nil {
		r.Set(1052, g.ID)
		e.UnionPersonalDaily(r)
	}
	for i := int64(1); i <= 64; i++ {
		r.Set(Key(26052, i), 0)
	}
	if g == nil {
		r.Set(1042, 0)
		for _, id := range []int64{1052, 3052, 4052, 5052, 6052, 11052, 13052, 14052, 15052, 21052, 25052, 1051, 6051, 5053, 6053, 7053} {
			r.Set(id, 0)
		}
		for _, id := range []int64{2052, 7052, 8052} {
			r.Set(id, "")
		}
		return
	}
	m := g.Members[r.ID]
	r.Set(21052, g.WallMile)
	assistants, elites := int64(0), int64(0)
	for _, member := range g.Members {
		if member.Job == 2 {
			assistants++
		}
		if member.Job == 3 {
			elites++
		}
	}
	r.Set(13052, assistants)
	r.Set(14052, elites)
	for i, id := range g.Builders {
		r.Set(Key(26052, int64(i+1)), id)
	}
	for id, v := range map[int64]any{1052: g.ID, 2052: g.Name, 3052: g.Level, 4052: g.Exp, 5052: g.Flag, 6052: g.Leader, 7052: g.Notice, 8052: g.Declare, 11052: len(g.Members), 15052: len(g.Applications), 25052: g.BuildValue, 39052: 1, 1051: m.Job, 6051: m.Joined, 5053: g.RandomJoin, 6053: g.RequireAge, 7053: g.NeedAge} {
		r.Set(id, v)
	}
}

func (e *Engine) unionDaily(g *UnionData, roles map[string]*storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if g.Day < day {
		g.Day = day
		g.BuildValue = 0
		g.DailyExp = 0
		g.Builders = nil
	}
	if g.Bargain != nil && g.Bargain.End <= e.Sec() {
		g.Bargain = nil
	}
	for _, m := range g.Members {
		r := roles[m.Account]
		if r == nil {
			continue
		}
		e.UnionPersonalDaily(r)
	}
}

func (e *Engine) UnionPersonalDaily(r *storage.Role) {
	if Get(r, 1052) == 0 {
		return
	}
	day := (e.Sec() + 28800) / 86400
	if state(r)["union:day"] >= day {
		return
	}
	state(r)["union:day"] = day
	for _, reward := range e.Config.Tables["UnionBuildReward"] {
		r.Set(Key(5051, reward.N("tid")), 0)
	}
	for _, id := range []int64{2051, 20051, 21051, 22051, 25052} {
		r.Set(id, 0)
	}
	for i := int64(1); i <= 64; i++ {
		r.Set(Key(26052, i), 0)
	}
}

// Guild and all current members are locked by TransactionMany. Membership changes
// found after the discovery read request a retry before any write is committed.
func (e *Engine) UnionCommand(shared *storage.Role, roles map[string]*storage.Role, actor *storage.Role, op string, args map[string]any) (any, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	if err = e.freezeWonderlandRegistration(shared); err != nil {
		return nil, err
	}
	n := func(key string) int64 { return gameconfig.Number(args[key]) }
	g := u.ForRole(actor.ID)
	for _, guild := range []*UnionData{g, u.Guilds[n("unionId")]} {
		if guild != nil {
			for _, m := range guild.Members {
				if roles[m.Account] == nil {
					return nil, ErrUnionParticipants
				}
			}
			e.unionDaily(guild, roles)
			e.pruneUnionAid(guild, roles)
		}
	}
	if Get(actor, Key(2004, 116)) == 0 {
		return nil, Deny("union module locked")
	}
	empty := map[string]any{}
	result := any(empty)
	join := func(target *UnionData) error {
		if g != nil || target == nil || Get(actor, 7051) > e.Sec() {
			return Deny("union join unavailable")
		}
		if len(target.Members) >= int(e.Config.Get("Union", target.Level).N("people_limit")) {
			return Deny("union full")
		}
		if target.NeedAge && Get(actor, 1007) < target.RequireAge {
			return Deny("union age requirement incomplete")
		}
		target.Members[actor.ID] = UnionMember{actor.ID, actor.Account, 4, e.Sec()}
		delete(target.Applications, actor.ID)
		g = target
		actor.Set(45051, e.Sec())
		actor.Set(8051, 0)
		return nil
	}
	leader := func() error {
		if g == nil || g.Leader != actor.ID {
			return Deny("union leader permission required")
		}
		return nil
	}
	switch op {
	case "river:upgrade":
		if g == nil {
			return nil, Deny("not in a union")
		}
		level := Get(actor, 3165)
		next := e.Config.Get("RiverAttr", level+1)
		if len(args) != 0 || level < 0 || next == nil || Get(actor, 6165) < next.N("count") {
			return nil, Deny("river training upgrade unavailable")
		}
		// Cumulative training count is a threshold, never a spendable resource.
		actor.Set(3165, level+1)
	case "boss:fight", "boss:gainBoxAward", "boss:gainDmgAward", "boss:getBoxAwardInfo", "boss:getBoxAwardList", "boss:oneKeyGainBox":
		if g == nil {
			return nil, Deny("not in a union")
		}
		result, err = e.unionBossCommand(g, roles, actor, strings.TrimPrefix(op, "boss:"), args)
		if err != nil {
			return nil, err
		}
	case "transfer", "cancelTransfer", "confirmTransfer":
		if err = e.unionTransfer(u, roles, actor, op, n("unionId")); err != nil {
			return nil, err
		}
		g = u.ForRole(actor.ID)
	case "create":
		name, _ := args["name"].(string)
		declaration, _ := args["declare"].(string)
		flag := e.Config.Get("UnionFlag", n("flag"))
		if g != nil || Get(actor, 7051) > e.Sec() || Get(actor, 5015) == 0 {
			return nil, Deny("union creation unavailable")
		}
		if !unionText(name, 2, 6) || !unionText(declaration, 1, 100) || flag == nil || flag.N("limit_lv") > 0 || flag.N("item") > 0 {
			return nil, Deny("invalid union identity")
		}
		for _, other := range u.Guilds {
			if other.Name == name {
				return nil, Deny("union name already used")
			}
		}
		if err = e.SpendUnionCreate(actor); err != nil {
			return nil, err
		}
		u.NextID++
		g = &UnionData{ID: u.NextID, Name: name, Declare: declaration, Flag: n("flag"), Level: 1, Leader: actor.ID, Created: e.Sec(), Members: map[int64]UnionMember{}, Applications: map[int64]UnionMember{}}
		g.ServerID = Get(actor, 1061)
		if g.ServerID <= 0 {
			g.ServerID = e.ServerID()
		}
		g.RandomJoin, _ = args["randAdd"].(bool)
		g.Members[actor.ID] = UnionMember{actor.ID, actor.Account, 1, e.Sec()}
		u.Guilds[g.ID] = g
		actor.Set(8051, 0)
	case "askJoin", "randomJoin":
		target := u.Guilds[n("unionId")]
		if target == nil || g != nil || Get(actor, 7051) > e.Sec() {
			return nil, Deny("union join unavailable")
		}
		if op == "randomJoin" && !target.RandomJoin {
			return nil, ErrUnionParticipants
		}
		if target.RandomJoin {
			if err = join(target); err != nil {
				return nil, err
			}
		} else {
			if target.NeedAge && Get(actor, 1007) < target.RequireAge {
				return nil, Deny("union age requirement incomplete")
			}
			if target.Applications == nil {
				target.Applications = map[int64]UnionMember{}
			}
			target.Applications[actor.ID] = UnionMember{actor.ID, actor.Account, 0, e.Sec()}
		}
	case "leave":
		if g == nil {
			return nil, Deny("not in a union")
		}
		if g.Leader == actor.ID && len(g.Members) > 1 {
			return nil, Deny("transfer leadership before leaving")
		}
		delete(g.Members, actor.ID)
		actor.Set(7051, e.Sec()+e.Config.Constants.N("UNION_LEAVE_CD"))
		if len(g.Members) == 0 {
			delete(u.Guilds, g.ID)
		}
		g = nil
	case "config":
		if g == nil || (g.Members[actor.ID].Job != 1 && g.Members[actor.ID].Job != 7) {
			return nil, Deny("union recruitment permission required")
		}
		if value, ok := args["randJoin"].(bool); ok {
			g.RandomJoin = value
		}
		if value, ok := args["needAge"].(bool); ok {
			g.NeedAge = value
		}
		if _, ok := args["requireAge"]; ok {
			if e.Config.Get("LeaderAge", n("requireAge")) == nil {
				return nil, Deny("invalid union age")
			}
			g.RequireAge = n("requireAge")
		}
	case "modify":
		if err = leader(); err != nil {
			return nil, err
		}
		if n("carriage") != 0 {
			return nil, Deny("union carriage change not implemented")
		}
		if name, ok := args["name"].(string); ok {
			if !unionText(name, 2, 6) || name == g.Name {
				return nil, Deny("invalid union name")
			}
			for _, other := range u.Guilds {
				if other.ID != g.ID && other.Name == name {
					return nil, Deny("union name already used")
				}
			}
			if err = Spend(actor, 101000, e.Config.Constants.N("UNION_CHANGE_NAME")); err != nil {
				return nil, err
			}
			g.Name = name
		}
		if notice, ok := args["notice"].(string); ok {
			if !unionText(notice, 0, 200) {
				return nil, Deny("invalid union notice")
			}
			g.Notice = notice
		}
		if declaration, ok := args["declare"].(string); ok {
			if !unionText(declaration, 1, 100) {
				return nil, Deny("invalid union declaration")
			}
			g.Declare = declaration
		}
		if _, ok := args["flag"]; ok {
			flag := e.Config.Get("UnionFlag", n("flag"))
			if flag == nil || flag.N("limit_lv") > g.Level || flag.N("item") > 0 {
				return nil, Deny("union flag unavailable")
			}
			g.Flag = n("flag")
		}
		if _, ok := args["decoration"]; ok {
			return nil, Deny("union decoration change not implemented")
		}
	case "refuseAllJoin":
		if g == nil || (g.Members[actor.ID].Job != 1 && g.Members[actor.ID].Job != 7) {
			return nil, Deny("union recruitment permission required")
		}
		for id := range g.Applications {
			delete(g.Transfers, id)
		}
		g.Applications = map[int64]UnionMember{}
	case "agreeJoin":
		if g == nil || (g.Members[actor.ID].Job != 1 && g.Members[actor.ID].Job != 7) {
			return nil, Deny("union recruitment permission required")
		}
		app, ok := g.Applications[n("roleId")]
		if !ok {
			return nil, Deny("union application not found")
		}
		member := roles[app.Account]
		if member == nil {
			return nil, ErrUnionParticipants
		}
		if transfer, ok := g.Transfers[member.ID]; ok {
			if err = e.validateUnionTransfer(u, member, g); err != nil || transfer.Source != Get(member, 1052) {
				return nil, Deny("transfer applicant unavailable")
			}
			transfer.ValidUntil = e.Sec() + e.Config.Constants.N("UNION_TRANSFER_APPLICATION_VALID")
			g.Transfers[member.ID] = transfer
			delete(g.Applications, member.ID)
			member.Set(39051, transfer.ValidUntil)
			break
		}
		if u.ForRole(member.ID) != nil || Get(member, 7051) > e.Sec() || Get(member, Key(2004, 116)) == 0 {
			return nil, Deny("applicant unavailable")
		}
		if len(g.Members) >= int(e.Config.Get("Union", g.Level).N("people_limit")) || g.NeedAge && Get(member, 1007) < g.RequireAge {
			return nil, Deny("union joining requirements incomplete")
		}
		g.Members[member.ID] = UnionMember{member.ID, member.Account, 4, e.Sec()}
		delete(g.Applications, member.ID)
		member.Set(45051, e.Sec())
		member.Set(8051, 0)
	case "setJob":
		if g == nil {
			return nil, Deny("not in a union")
		}
		job, id := n("job"), n("toRoleId")
		member, ok := g.Members[id]
		actorJob := g.Members[actor.ID].Job
		if !ok || id == actor.ID || member.Job == 1 || job == member.Job || job < 2 || job > 9 {
			return nil, Deny("invalid union appointment")
		}
		if actorJob != 1 && (actorJob != 2 && actorJob != 6 || job != 3 && job != 4 || member.Job != 3 && member.Job != 4) {
			return nil, Deny("union appointment permission required")
		}
		if (job == 5 || job == 6 || job == 7) && Get(roles[member.Account], 3051) < e.Config.Constants.N("UNION_GIVE_LIMIT") {
			return nil, Deny("union appointment contribution incomplete")
		}
		if job != 4 {
			field := map[int64]string{2: "side_leader_num", 3: "elite_num", 5: "diplomat_num", 6: "adviser_num", 7: "recruiter_num", 8: "beauty_num", 9: "warrior_num"}[job]
			count := int64(0)
			for _, other := range g.Members {
				if other.Job == job {
					count++
				}
			}
			if count >= e.Config.Get("Union", g.Level).N(field) {
				return nil, Deny("union appointment capacity reached")
			}
		}
		member.Job = job
		g.Members[id] = member
	case "kick", "transLeader":
		if err = leader(); err != nil {
			return nil, err
		}
		id := n("toRoleId")
		member, ok := g.Members[id]
		if !ok || id == actor.ID {
			return nil, Deny("invalid union member")
		}
		if op == "kick" {
			delete(g.Members, id)
			roles[member.Account].Set(7051, e.Sec()+e.Config.Constants.N("UNION_KICK_CD"))
		} else {
			old := g.Members[actor.ID]
			old.Job = 4
			g.Members[actor.ID] = old
			member.Job = 1
			g.Members[id] = member
			g.Leader = id
		}
	case "build":
		if g == nil || n("type") != 1 {
			return nil, Deny("union construction unavailable")
		}
		ad, _ := args["isAd"].(bool)
		row := e.Config.Get("UnionBuild", 1)
		if ad {
			if Get(actor, 22051) >= e.Config.Constants.N("UNION_BUILD_AD") {
				return nil, Deny("free construction daily limit")
			}
			actor.Set(22051, Get(actor, 22051)+1)
		} else {
			count := Get(actor, 21051)
			costs := e.Config.Constants.A("UNION_BUILD_COST")
			if count < 0 || count >= row.N("build_limit") || count >= int64(len(costs)) {
				return nil, Deny("construction daily limit")
			}
			if err = Spend(actor, e.Config.Constants.N("UNION_BUILD_COST_ITEM"), gameconfig.Number(costs[count])); err != nil {
				return nil, err
			}
			actor.Set(21051, count+1)
		}
		gain := max(0, min(row.N("union_add_score"), e.Config.Constants.N("UNION_EXP_DAILY_MAX")-g.DailyExp))
		eligible := false
		for _, id := range g.Builders {
			if id == actor.ID {
				eligible = true
				break
			}
		}
		if !eligible && len(g.Builders) < int(e.Config.Get("Union", g.Level).N("exp_role_num")) {
			g.Builders = append(g.Builders, actor.ID)
			eligible = true
		}
		if !eligible {
			gain = 0
		}
		g.DailyExp += gain
		g.Exp += gain
		g.BuildValue += row.N("build_add_value")
		for e.Config.Get("Union", g.Level+1) != nil && g.Exp >= e.Config.Get("Union", g.Level).N("lv_value") {
			g.Level++
		}
		actor.Set(2051, Get(actor, 2051)+row.N("union_person_score"))
		actor.Set(3051, Get(actor, 3051)+row.N("union_person_score"))
		actor.Set(28051, Get(actor, 28051)+1)
		a := NewAward()
		for id, count := range map[int64]int64{101003: row.N("union_person_score"), 101002: gain, 101041: row.N("build_add_value")} {
			if err = e.Grant(actor, a, id, count); err != nil {
				return nil, err
			}
		}
		if err = e.grantLists(actor, a, row.A("build_items"), row.A("build_counts")); err != nil {
			return nil, err
		}
		e.startUnionBargain(g)
		result = a
	case "unionAid", "aidOthers", "getAidList":
		if g == nil {
			return nil, Deny("not in a union")
		}
		result, err = e.unionAidCommand(g, roles, actor, op, args)
		if err != nil {
			return nil, err
		}
	case "bargain", "bargainBuy":
		if g == nil {
			return nil, Deny("not in a union")
		}
		result, err = e.unionBargainCommand(g, actor, op)
		if err != nil {
			return nil, err
		}
	case "buildGreatWall":
		if g == nil {
			return nil, Deny("not in a union")
		}
		result, err = e.buildGreatWall(g, roles, actor, args)
		if err != nil {
			return nil, err
		}
	case "buildAward":
		if g == nil {
			return nil, Deny("not in a union")
		}
		a := NewAward()
		claimed := false
		for _, row := range e.Config.Tables["UnionBuildReward"] {
			if Get(actor, Key(5051, row.N("tid"))) == 0 && g.BuildValue >= row.N("need_value") {
				if err = e.grantLists(actor, a, row.A("award_item"), row.A("award_count")); err != nil {
					return nil, err
				}
				actor.Set(Key(5051, row.N("tid")), 1)
				claimed = true
			}
		}
		if !claimed {
			return nil, Deny("union construction reward unavailable")
		}
		result = a
	case "confirmEnter", "confirmPopupJob", "confirmPopupLevel":
		if g == nil {
			return nil, Deny("not in a union")
		}
		switch op {
		case "confirmEnter":
			if Get(actor, 4051) == 0 {
				if err = e.Grant(actor, NewAward(), 110063, 1); err != nil {
					return nil, err
				}
				actor.Set(4051, 1)
			}
			actor.Set(8051, 1)
		case "confirmPopupJob":
			actor.Set(10051, g.Members[actor.ID].Job)
			actor.Set(26051, 0)
		case "confirmPopupLevel":
			actor.Set(9051, g.Level)
		}
	default:
		return nil, Deny("union operation not implemented")
	}
	if g != nil {
		e.pruneUnionAid(g, roles)
	}
	bossRanks := map[int64]int64{}
	projectedGrades := map[int64]bool{}
	for _, row := range e.unionBossStandings(u) {
		bossRanks[row.ID] = row.Rank
	}
	for _, r := range roles {
		if r.Account == shared.Account {
			continue
		}
		e.projectUnion(r, u.ForRole(r.ID))
		if guild := u.ForRole(r.ID); guild != nil && !projectedGrades[guild.ID] {
			if err = e.ProjectUnionGrade(shared, guild, roles); err != nil {
				return nil, err
			}
			projectedGrades[guild.ID] = true
		}
		r.Set(36052, bossRanks[Get(r, 1052)])
	}
	if err = writePrivate(shared, "unions", u); err != nil {
		return nil, err
	}
	if err = e.ProjectUnionMetadata(shared, roles); err != nil {
		return nil, err
	}
	return result, nil
}

func (e *Engine) SpendUnionCreate(r *storage.Role) error {
	return Spend(r, 101000, e.Config.Constants.N("CREATE_UNION_COST"))
}

func (e *Engine) UnionSummary(g *UnionData, viewer int64) map[string]any {
	_, apply := g.Applications[viewer]
	valid := g.Transfers[viewer].ValidUntil
	if valid <= e.Sec() {
		valid = 0
	}
	return map[string]any{"id": g.ID, "name": g.Name, "level": g.Level, "exp": g.Exp, "flag": g.Flag, "leader": g.Leader, "notice": g.Notice, "declare": g.Declare, "memberCount": len(g.Members), "memCount": len(g.Members), "peopleLimit": e.Config.Get("Union", g.Level).N("people_limit"), "randomJoin": g.RandomJoin, "randJoin": g.RandomJoin, "needAge": g.NeedAge, "requireAge": g.RequireAge, "apply": apply, "applyTransfer": valid, "power": int64(0), "serverId": e.UnionServerID(g), "serverName": e.unionServerName(g), "decoration": 0, "carriage": 0}
}

func (e *Engine) UnionQuery(shared, actor *storage.Role, op string, args map[string]any) (any, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	switch op {
	case "bargainRecord", "noBargain":
		return e.unionBargainQuery(g, op)
	case "getGreatWallBuildRank", "getGreatWallBuildRoles":
		if g == nil {
			return nil, Deny("not in a union")
		}
		if op == "getGreatWallBuildRoles" {
			return append([]int64{}, g.WallBuilders...), nil
		}
		ranks := []map[string]any{}
		for id, mile := range g.WallContributions {
			ranks = append(ranks, map[string]any{"id": id, "mile": mile})
		}
		sort.Slice(ranks, func(i, j int) bool {
			a, b := ranks[i]["mile"].(int64), ranks[j]["mile"].(int64)
			return a > b || a == b && ranks[i]["id"].(int64) < ranks[j]["id"].(int64)
		})
		return ranks, nil
	case "queryList":
		out := []any{}
		ids := []int64{}
		for id := range u.Guilds {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		filter, _ := args["not_full"].(bool)
		for _, id := range ids {
			guild := u.Guilds[id]
			if filter && len(guild.Members) >= int(e.Config.Get("Union", guild.Level).N("people_limit")) {
				continue
			}
			out = append(out, e.UnionSummary(guild, actor.ID))
			if len(out) >= int(e.Config.Constants.N("UNION_LIST_FULL")) {
				break
			}
		}
		return out, nil
	case "getUnionDetail", "findUnion":
		id := gameconfig.Number(args["unionId"])
		if op == "getUnionDetail" {
			if npc := ActivityDisplayUnionCache(id, e.ServerID()); npc != nil {
				guild := &UnionData{ID: id, Name: npc["name"].(string), Level: 6, Flag: 1, Leader: npc["leader"].(int64), ServerID: e.ServerID(), Members: map[int64]UnionMember{}, Applications: map[int64]UnionMember{}, Transfers: map[int64]UnionTransfer{}}
				info := e.UnionSummary(guild, actor.ID)
				info["members"], info["trophies"], info["unionGradeInfoList"] = []any{}, []any{}, []any{}
				info["totalPower"], info["power"], info["leaderName"] = int64(100000), int64(100000), ""
				return info, nil
			}
		}
		if op == "findUnion" {
			info, _ := args["info"].(string)
			for _, guild := range u.Guilds {
				if guild.Name == info || fmt.Sprint(guild.ID) == info {
					return e.UnionSummary(guild, actor.ID), nil
				}
			}
		} else if guild := u.Guilds[id]; guild != nil {
			return e.UnionSummary(guild, actor.ID), nil
		}
		return nil, Deny("union not found")
	case "queryMembers":
		if g == nil {
			return nil, Deny("not in a union")
		}
		out := []any{}
		for _, m := range g.Members {
			out = append(out, map[string]any{"id": m.ID, "roleId": m.ID, "job": m.Job, "joinTime": m.Joined})
		}
		return out, nil
	case "randShowMember":
		if g == nil {
			return nil, Deny("not in a union")
		}
		out := []int64{}
		for id := range g.Members {
			out = append(out, id)
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		if limit := int(e.Config.Constants.N("UNION_RANDOM_COUNT")); limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return out, nil
	case "joinList":
		if g == nil || (g.Members[actor.ID].Job != 1 && g.Members[actor.ID].Job != 7) {
			return nil, Deny("union leader permission required")
		}
		out := []any{}
		for _, m := range g.Applications {
			transfer, isTransfer := g.Transfers[m.ID]
			out = append(out, map[string]any{"roleId": m.ID, "sec": m.Joined, "grade": 0, "transfer": isTransfer, "validTime": transfer.ValidUntil})
		}
		return out, nil
	}
	return nil, Deny("union query not implemented")
}
