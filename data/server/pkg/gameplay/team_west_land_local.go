package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const teamWestLandEnergyID int64 = 178002

// Local rules are the user-authorized simulator policy. Existing explicitly
// bound rules remain authoritative; requests never supply or overwrite rules.
func (e *Engine) EnsureTeamWestLandLocalRules(world *storage.Role) error {
	if e.Config == nil {
		return Deny("teamWestLand configuration unavailable")
	}
	energy := e.Config.Get("Item", teamWestLandEnergyID)
	ep := energy.A("effect_param")
	if energy.N("effect") != 11 || len(ep) != 4 || gameconfig.Number(ep[0]) <= 0 || gameconfig.Number(ep[1]) <= 0 || gameconfig.Number(ep[3]) <= 0 {
		return Deny("teamWestLand energy configuration unavailable")
	}
	const localKey = "teamWestLand:local-rules:867"
	begin, end, _ := e.activityPeriod()
	if len(world.Data[TeamWestLandRulesKey]) > 0 && len(world.Data[localKey]) == 0 {
		return nil
	}
	if old, err := TeamWestLandBoundTeamRules(world); err == nil && old.Begin == begin {
		return nil
	}
	if e.Config == nil || e.Config.Get("TeamWestLandMission", 1) == nil || e.Config.Get("TeamWestLandMap", 1) == nil {
		return Deny("teamWestLand map configuration unavailable")
	}
	if err := writePrivate(world, localKey, 1); err != nil {
		return err
	}
	return writePrivate(world, TeamWestLandRulesKey, TeamWestLandTeamRules{TeamWestLandMarkRules: TeamWestLandMarkRules{begin, end}, NameLimit: 12, CreateItem: 101000, CreateCost: 10, ApplyLimit: 20, UserApplyLimit: 5, JoinCD: 60, PageSize: 10})
}

type TeamWestLandExplorer struct {
	Chapter, Point, Energy, LastRecover, Help, Damage, Spent int64
	FundClaimed                                              bool
}
type TeamWestLandChapter struct {
	ID, Map, Seed int64
	Points        map[int64]gameconfig.Row
	Events        map[int64]int64
	Claimed       map[int64]bool
	Announced     bool
}

func westLandSeed(begin, team, chapter int64) uint64 {
	x := uint64(begin) ^ uint64(team)*0x9e3779b97f4a7c15 ^ uint64(chapter)*0xbf58476d1ce4e5b9
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}
func (e *Engine) westLandGenerate(p *TeamWestLandExploreState, t *TeamWestLandExploreTeam, id int64) (*TeamWestLandChapter, error) {
	if t.Chapters == nil {
		t.Chapters = map[int64]*TeamWestLandChapter{}
	}
	if c := t.Chapters[id]; c != nil {
		return c, nil
	}
	mission := e.Config.Get("TeamWestLandMission", id)
	if mission == nil {
		return nil, Deny("teamWestLand chapter unavailable")
	}
	mapID := mission.N("map")
	if mapID <= 0 {
		mapID = 1
	}
	m := e.Config.Get("TeamWestLandMap", mapID)
	if m == nil || len(m.A("cfg")) < 2 {
		return nil, Deny("teamWestLand map unavailable")
	}
	seed := westLandSeed(p.Begin, t.Number, id)
	c := &TeamWestLandChapter{ID: id, Map: mapID, Seed: int64(seed & 0x1fffffffffffff), Points: map[int64]gameconfig.Row{}, Events: map[int64]int64{}, Claimed: map[int64]bool{}}
	for i := range m.A("cfg") {
		point := int64(i + 1)
		event := westLandPickEvent(id, westLandSeed(int64(seed), point, id))
		if event == 0 {
			return nil, Deny("teamWestLand event configuration unavailable")
		}
		c.Events[point] = event
		c.Points[point] = gameconfig.Row{"pointId": point, "status": int64(0), "eventId": int64(0), "belongPlayerId": int64(0)}
	}
	c.Points[1]["status"] = int64(4)
	t.Chapters[id] = c
	return c, nil
}
func westLandDone(c *TeamWestLandChapter) bool {
	for _, p := range c.Points {
		if p.N("status") < 4 {
			return false
		}
	}
	return true
}
func (e *Engine) westLandAdjacent(c *TeamWestLandChapter, id int64) []int64 {
	out := []int64{}
	for _, raw := range e.Config.Get("TeamWestLandMap", c.Map).A("path") {
		a, ok := raw.([]any)
		if !ok || len(a) != 2 {
			continue
		}
		x, y := gameconfig.Number(a[0])+1, gameconfig.Number(a[1])+1
		if x == id {
			out = append(out, y)
		}
		if y == id {
			out = append(out, x)
		}
	}
	return out
}
func (e *Engine) westLandReachable(c *TeamWestLandChapter, from, to int64, hidden bool) bool {
	if c.Points[from] == nil || c.Points[to] == nil {
		return false
	}
	seen := map[int64]bool{from: true}
	queue := []int64{from}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, n := range e.westLandAdjacent(c, v) {
			if seen[n] {
				continue
			}
			if n == to && (hidden || c.Points[n].N("status") >= 2) {
				return true
			}
			if c.Points[n].N("status") >= 2 {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return from == to
}
func (e *Engine) westLandChapterView(c *TeamWestLandChapter) map[string]any {
	points := []any{}
	frontier := []int64{}
	ids := []int64{}
	done := int64(0)
	for id := range c.Points {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		p := c.Points[id]
		if p.N("status") >= 2 {
			points = append(points, p)
		}
		if p.N("status") >= 4 {
			done++
		}
		if p.N("status") == 0 {
			for _, n := range e.westLandAdjacent(c, id) {
				if c.Points[n].N("status") >= 2 {
					frontier = append(frontier, id)
					break
				}
			}
		}
	}
	return map[string]any{"chapterId": c.ID, "chapterType": int64(1), "mapTid": c.Map, "generatedPoints": points, "frontierPointIds": frontier, "advanceReady": westLandDone(c), "progressPermillage": done * 1000 / int64(len(ids)), "totalPointNum": len(ids), "revealedPointNum": len(points), "finishedPointNum": done}
}
func (e *Engine) westLandMemberView(p *TeamWestLandExploreState, t *TeamWestLandExploreTeam, id int64) map[string]any {
	x := t.Explorers[id]
	if x == nil {
		return nil
	}
	out := teamWestLandUserView(p, id)
	for k, v := range map[string]any{"chapterId": x.Chapter, "pointId": x.Point, "energy": x.Energy, "energyMax": e.westLandEnergyCap(), "lastEnergyRecoverTime": x.LastRecover, "helpNum": x.Help, "buffs": []any{}, "gifts": []any{}, "hp": int64(1000), "maxHp": int64(1000)} {
		out[k] = v
	}
	return out
}
func (e *Engine) westLandView(p *TeamWestLandExploreState, t *TeamWestLandExploreTeam, id int64) map[string]any {
	x := t.Explorers[id]
	var mate any
	for other := range t.Members {
		if other != id {
			mate = e.westLandMemberView(p, t, other)
		}
	}
	return map[string]any{"self": e.westLandMemberView(p, t, id), "teammate": mate, "team": teamWestLandTeamView(p, t), "currentChapter": e.westLandChapterView(t.Chapters[x.Chapter])}
}
func (e *Engine) westLandLog(actor *storage.Role, begin, chapter, event, kind int64, reward *Award) error {
	logs, err := readPrivate[TeamWestLandLogs](actor, TeamWestLandLogsKey)
	if err != nil {
		return err
	}
	if logs.Begin != begin {
		logs = TeamWestLandLogs{Account: actor.Account, RoleID: actor.ID, Begin: begin}
	}
	if logs.Account != actor.Account || logs.RoleID != actor.ID {
		return Deny("teamWestLand log ownership")
	}
	raw, _ := json.Marshal(reward)
	logs.Logs = append(logs.Logs, TeamWestLandLog{LogType: kind, UserID: actor.ID, ChapterID: chapter, EventID: event, Reward: string(raw)})
	if len(logs.Logs) > 1000 {
		logs.Logs = logs.Logs[len(logs.Logs)-1000:]
	}
	return writePrivate(actor, TeamWestLandLogsKey, logs)
}

// All commands run inside the same actor/world durable transaction as teams.
func (e *Engine) TeamWestLandExploreCommand(world, actor *storage.Role, rules TeamWestLandTeamRules, op string, args gameconfig.Row, noticeRooms ...*storage.Role) (any, error) {
	if !rules.valid() || args.N("activityId") != 867 || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand exploration unavailable")
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	u := p.Users[actor.ID]
	if p.Begin != rules.Begin || u == nil || u.Account != actor.Account {
		return nil, Deny("teamWestLand membership required")
	}
	t := p.Teams[u.Team]
	if t == nil || t.Members[actor.ID] != actor.Account {
		return nil, Deny("teamWestLand team required")
	}
	if t.CurrentChapter == 0 {
		t.CurrentChapter = 1
	}
	if t.Explorers == nil {
		t.Explorers = map[int64]*TeamWestLandExplorer{}
	}
	c, err := e.westLandGenerate(&p, t, t.CurrentChapter)
	if err != nil {
		return nil, err
	}
	t.Points = c.Points
	x := t.Explorers[actor.ID]
	if x == nil {
		x = &TeamWestLandExplorer{Chapter: t.CurrentChapter, Point: 1, Energy: e.westLandEnergyCap(), LastRecover: e.Sec(), Help: 10, Damage: 60}
		t.Explorers[actor.ID] = x
	}
	c = t.Chapters[x.Chapter]
	if c == nil {
		return nil, Deny("teamWestLand saved chapter missing")
	}
	e.westLandRecover(x)
	reward := NewAward()
	var out any
	switch op {
	case "exploreEnter":
		out = map[string]any{"view": e.westLandView(&p, t, actor.ID)}
	case "chapterDetail":
		q := t.Chapters[args.N("chapterId")]
		if q == nil {
			return nil, Deny("teamWestLand chapter not reached")
		}
		out = map[string]any{"chapter": e.westLandChapterView(q), "self": e.westLandMemberView(&p, t, actor.ID)}
	case "movePoint":
		if args.N("chapterId") != x.Chapter || !e.westLandReachable(c, x.Point, args.N("pointId"), false) {
			return nil, Deny("teamWestLand path blocked")
		}
		x.Point = args.N("pointId")
		out = map[string]any{"self": e.westLandMemberView(&p, t, actor.ID)}
	case "explorePoint":
		id := args.N("pointId")
		point := c.Points[id]
		if args.N("chapterId") != x.Chapter || point == nil || point.N("status") != 0 || !e.westLandReachable(c, x.Point, id, true) || x.Energy < 1 {
			return nil, Deny("teamWestLand point unavailable")
		}
		westLandSpendEnergy(x, 1)
		x.Point = id
		event := c.Events[id]
		point["eventId"] = event
		point["eventType"] = westLandEventType(event)
		point["belongPlayerId"] = actor.ID
		point["status"] = int64(2)
		restored, score := int64(0), int64(0)
		cfg := westLandEventConfig(event)
		if cfg.ID == 0 {
			return nil, Deny("teamWestLand event configuration unavailable")
		}
		if cfg.Type == 11 || cfg.Type == 12 {
			hp := cfg.HP + x.Chapter*10
			if cfg.Type == 12 {
				hp *= 2
			}
			point["monster"] = map[string]any{"eventId": event, "finderId": actor.ID, "helperId": int64(0), "maxHp": hp, "leftHp": hp, "marked": false, "killed": false, "finderAttacked": false, "assistantAttacked": false, "finderRewardReceived": false, "helperRewardReceived": false}
		} else {
			point["status"] = int64(4)
			if cfg.Type == 41 {
				restored = min(cfg.RestoreEnergy, e.westLandEnergyCap()-x.Energy)
				x.Energy = min(e.westLandEnergyCap(), x.Energy+cfg.RestoreEnergy)
			}
			if err = e.grantWestLandPrizes(actor, reward, cfg.Rewards); err != nil {
				return nil, err
			}
			u.Score += cfg.Score
			t.TotalScore += cfg.Score
			score = cfg.Score
		}
		point["reward"] = reward
		if cfg.Type == 21 && len(noticeRooms) > 0 {
			if err = e.westLandNotice(noticeRooms[0], actor, map[string]any{"type": 3, "playerId": actor.ID, "eventId": event, "awardData": reward}); err != nil {
				return nil, err
			}
		}
		if err = e.westLandLog(actor, p.Begin, x.Chapter, event, 1, reward); err != nil {
			return nil, err
		}
		view := e.westLandView(&p, t, actor.ID)
		view["exploreResult"] = point
		out = map[string]any{"view": view, "reward": reward, "autoExploreResults": []any{}, "previewedPointIds": []int64{}, "restoreEnergy": restored, "score": score}
	case "goNextChapter":
		if args.N("chapterId") != x.Chapter || !westLandDone(c) {
			return nil, Deny("teamWestLand chapter incomplete")
		}
		if c.Claimed == nil {
			c.Claimed = map[int64]bool{}
		}
		if !c.Claimed[actor.ID] {
			if err = e.grantWestLandPrizes(actor, reward, westLandChapterConfig(x.Chapter).Rewards); err != nil {
				return nil, err
			}
			c.Claimed[actor.ID] = true
			if err = e.westLandLog(actor, p.Begin, x.Chapter, 0, 6, reward); err != nil {
				return nil, err
			}
			if !c.Announced && len(noticeRooms) > 0 {
				if err = e.westLandNotice(noticeRooms[0], actor, map[string]any{"type": 2, "playerId": actor.ID, "chapterId": x.Chapter}); err != nil {
					return nil, err
				}
				c.Announced = true
			}
		}
		if e.Config.Get("TeamWestLandMission", x.Chapter+1) == nil {
			out = map[string]any{"view": e.westLandView(&p, t, actor.ID), "reward": reward}
			break
		}
		next, er := e.westLandGenerate(&p, t, x.Chapter+1)
		if er != nil {
			return nil, er
		}
		x.Chapter++
		x.Point = 1
		t.CurrentChapter = max(t.CurrentChapter, x.Chapter)
		t.Points = next.Points
		out = map[string]any{"view": e.westLandView(&p, t, actor.ID), "reward": reward}
	case "catchUpChapter":
		if x.Chapter >= t.CurrentChapter {
			return nil, Deny("teamWestLand already current")
		}
		x.Chapter = t.CurrentChapter
		x.Point = 1
		out = map[string]any{"view": e.westLandView(&p, t, actor.ID)}
	default:
		return e.teamWestLandCombatCommand(world, actor, rules, &p, t, x, c, op, args)
	}
	e.westLandProjectEnergy(actor, x)
	actor.Set(1330, int64(867))
	actor.Set(9330, t.Number)
	actor.Set(13330, x.Chapter)
	actor.Set(Key(13005, 178004), u.Score)
	if err = writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Engine) westLandNotice(room, actor *storage.Role, data map[string]any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return e.appendActivityNotice(room, actor, "1005-867", 26, string(raw), []any{})
}

func (e *Engine) TeamWestLandLocalMain() any {
	return e.genericMain(ActivityDefinition{ID: 867, Type: 277, Child: 1, Name: "凿空西域"})
}
func (e *Engine) TeamWestLandLocalDetail(actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand locked")
	}
	chapters := []any{}
	for _, r := range e.Config.Tables["TeamWestLandMission"] {
		cfg := westLandChapterConfig(r.N("tid"))
		chapters = append(chapters, map[string]any{"id": r.N("tid"), "type": 1, "map": r.N("map"), "param": r["show_name"], "energy": 1, "event": westLandEventWeights(cfg), "reward": activityPrizeString(cfg.Rewards, "|")})
	}
	events := []any{}
	for _, cfg := range westLandCatalog.Events {
		events = append(events, map[string]any{"eventId": cfg.ID, "eventType": cfg.Type, "param": fmt.Sprint(cfg.RestoreEnergy), "reward": activityPrizeString(cfg.Rewards, "|") + ",100", "assistReward": activityPrizeString(cfg.Rewards, "|"), "score": cfg.Score, "hp": cfg.HP})
	}
	unique, _ := json.Marshal(map[string]any{"t_s_activity_chapter": chapters, "t_s_activity_event": events})
	params := []any{}
	for _, kv := range [][2]string{{"TEAM_WEST_LAND_INT_ENERGY", fmt.Sprint(e.westLandEnergyCap())}, {"TEAM_WEST_LAND_ENERGY_ID", "178002"}, {"TEAM_WEST_LAND_ENERGY_ITEM_ID", "178002"}, {"TEAM_WEST_LAND_ENERGY_RECOVER_INTERVAL", fmt.Sprint(e.westLandEnergyInterval())}, {"TEAM_WEST_LAND_INIT_HELP_TIMES", "10"}, {"TEAM_WEST_LAND_CONSUME_ENERGY_HELP_TIMES", "10|1"}, {"TEAM_WEST_LAND_HELP_ASSIST_SCORE", "10"}, {"TEAM_WEST_LAND_HELP_MIN_DAMAGE_RATE", "1"}, {"TEAM_WEST_LAND_MALL_KEEP_TIME", "3600"}, {"TEAM_WEST_LAND_CONGRATULATE_REWARD", "1"}, {"TEAM_WEST_LAND_LOG_LIMIT", "100"}, {"TEAM_WEST_LAND_AUTO_UNLOCK_SCORE", "100"}, {"TEAM_WEST_LAND_NAME_LENGTH_LIMIT", "12"}, {"TEAM_WEST_LAND_CREATE_NEED_INGOTS", "101000=10"}, {"TEAM_WEST_LAND_APPLY_MAX_LIMIT", "20"}, {"TEAM_WEST_LAND_USER_APPLY_MAX_LIMIT", "5"}, {"TEAM_WEST_LAND_JOIN_CD", "60"}, {"EVERY_DAY_PLAY_BEGIN_HOUR", "0"}, {"EVERY_DAY_PLAY_END_HOUR", "24"}, {"TEAM_WEST_LAND_TEAM_LIST_PAGE_SIZE", "10"}, {"STORE_SCORE_ID", "101000"}, {"IS_OPEN_PLOY", "0"}, {"TEAM_WEST_LAND_TEAM_FUND_ACTIVATE_REWARD", "100001=10"}, {"TEAM_WEST_LAND_TEAM_FUND_SCORE_LIMIT", "100"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	base, err := e.GenericActivityDetail(actor, 867)
	if err != nil {
		return nil, err
	}
	out := base.(map[string]any)
	detail := out["detailConfig"].(map[string]any)
	common := detail["commonConfig"].(map[string]any)
	detail["uniqueConfig"] = string(unique)
	common["paramConfig"] = params
	for _, raw := range common["mallConfig"].([]any) {
		m := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		id := gameconfig.Number(m["id"])
		if id == 1 {
			m["shopType"] = int64(348)
			m["name"] = "西行秘令"
		} else if id == 2 {
			m["shopType"] = int64(350)
			m["name"] = "使团秘令"
		}
	}
	if err := stampActivityConfig(out); err != nil {
		return nil, err
	}
	return out, nil
}
