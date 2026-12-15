package gameplay

import (
	"crypto/rand"
	"math"
	"math/big"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type CeremonyMember struct {
	RoleID    int64           `json:"roleId" msgpack:"roleId"`
	Index     int64           `json:"index" msgpack:"index"`
	JoinTime  int64           `json:"joinTime" msgpack:"joinTime"`
	TitleTid  int64           `json:"titleTid" msgpack:"titleTid"`
	LeaderAge int64           `json:"leaderAge" msgpack:"leaderAge"`
	Owner     bool            `json:"owner" msgpack:"owner"`
	Team      battle.Team     `json:"team" msgpack:"-"`
	Bonuses   map[int64]int64 `json:"bonuses" msgpack:"-"`
}

type CeremonyRecord struct {
	TargetID int64 `json:"targetId" msgpack:"targetId"`
	RoleID   int64 `json:"roleId" msgpack:"roleId"`
	Time     int64 `json:"time" msgpack:"time"`
	Type     int64 `json:"type" msgpack:"type"`
	RoomID   int64 `json:"roomId" msgpack:"roomId"`
	EndTime  int64 `json:"endTime" msgpack:"endTime"`
}

type CeremonyRoom struct {
	ID, OwnerID, UnionID, Start, End, Age, Title, Bonus, Rate int64
	Members                                                   map[int64]CeremonyMember
	Records                                                   []CeremonyRecord
	Finished                                                  bool
}

type CeremonyReceipt struct {
	RoomID, Count, Sec, KickID int64
	Owner                      bool
}

type CeremonyRegistry struct {
	NextID  int64
	Rooms   map[int64]*CeremonyRoom
	Pending map[int64][]CeremonyReceipt
	Defends map[int64][]CeremonyRecord
	Enemies map[int64]map[int64]int64
}

func readCeremonies(shared *storage.Role) (*CeremonyRegistry, error) {
	c, err := readPrivate[*CeremonyRegistry](shared, "ceremonies")
	if c == nil {
		c = &CeremonyRegistry{}
	}
	if c.Rooms == nil {
		c.Rooms = map[int64]*CeremonyRoom{}
	}
	if c.Pending == nil {
		c.Pending = map[int64][]CeremonyReceipt{}
	}
	if c.Defends == nil {
		c.Defends = map[int64][]CeremonyRecord{}
	}
	if c.Enemies == nil {
		c.Enemies = map[int64]map[int64]int64{}
	}
	return c, err
}

func (e *Engine) CeremonyDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if state(r)["ceremony:day"] != day {
		state(r)["ceremony:day"] = day
		r.Set(1109, 0)
	}
	// This flag invites the client to fetch shared settlement state. Assets are
	// only granted by the atomic shared-registry/role settlement transaction.
	if end := Get(r, 10109); end > 0 && end <= e.Sec() {
		r.Set(4109, max(1, Get(r, 4109)))
	}
}

func (e *Engine) ceremonyReceipt(c *CeremonyRegistry, room *CeremonyRoom, m CeremonyMember, until, kick int64) {
	seconds := max(0, min(until, room.End)-m.JoinTime)
	count := seconds / 60 * room.Rate
	if m.Owner {
		count *= e.Config.Constants.N("CERE_LEADER_RATE")
	}
	c.Pending[m.RoleID] = append(c.Pending[m.RoleID], CeremonyReceipt{room.ID, count, seconds, kick, m.Owner})
}

func (e *Engine) settleCeremonies(c *CeremonyRegistry) {
	for id, room := range c.Rooms {
		if !room.Finished && room.End <= e.Sec() {
			for _, member := range room.Members {
				e.ceremonyReceipt(c, room, member, room.End, 0)
			}
			room.Finished = true
		}
		if room.Finished && room.End < e.Sec()-30*86400 {
			delete(c.Rooms, id)
		}
	}
}

func (e *Engine) projectCeremony(r *storage.Role, c *CeremonyRegistry) {
	for key := range r.Attributes {
		// Only the two room-indexed attributes are replaced; preferences persist.
		if id, err := strconv.ParseInt(key, 10, 64); err == nil && (id%100000 == 11109 || id%100000 == 12109) {
			r.Set(id, false)
		}
	}
	end := int64(0)
	for id, room := range c.Rooms {
		if room.Finished {
			continue
		}
		for _, member := range room.Members {
			if member.RoleID == r.ID {
				r.Set(Key(12109, id), true)
				if member.Owner {
					r.Set(Key(11109, id), true)
				}
				end = max(end, room.End)
			}
		}
	}
	r.Set(10109, end)
	r.Set(4109, len(c.Pending[r.ID]))
}

func (e *Engine) ceremonyView(room *CeremonyRoom) any {
	members := []CeremonyMember{}
	for _, m := range room.Members {
		members = append(members, m)
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Index < members[j].Index })
	return map[string]any{"roomId": room.ID, "roomInfo": map[string]any{"roleId": room.OwnerID, "leaderAge": room.Age, "titleTid": room.Title, "otherBonuses": room.Bonus, "startTime": room.Start, "endTime": room.End, "memList": members}}
}

func (e *Engine) ceremonyActiveCounts(c *CeremonyRegistry, id int64) (own, join int64) {
	for _, room := range c.Rooms {
		if !room.Finished {
			for _, m := range room.Members {
				if m.RoleID == id {
					if m.Owner {
						own++
					} else {
						join++
					}
				}
			}
		}
	}
	return
}

func (e *Engine) ceremonyMember(r *storage.Role, index int64, owner bool) (CeremonyMember, error) {
	m := CeremonyMember{RoleID: r.ID, Index: index, JoinTime: e.Sec(), LeaderAge: e.Config.Get("Leader", Get(r, 5001)).N("leader_age"), Owner: owner}
	title := Get(r, 6003)
	if e.Config.Get("LeaderTitle", title) != nil && Get(r, Key(12003, title)) > e.Sec() {
		m.TitleTid = title
	}
	name, _ := r.Attributes["7001"].(string)
	m.Team = battle.Team{RoleID: r.ID, Name: name, Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 {
			return m, Deny("giant not owned")
		}
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return m, err
		}
		g, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return m, err
		}
		m.Team.Giants = append(m.Team.Giants, g)
		m.Team.Attack += g.Attack
		m.Team.HP += g.HP
	}
	if err := e.companionTeam(r, &m.Team); err != nil {
		return m, err
	}
	m.Team.MaxHP = m.Team.HP
	m.Bonuses = m.Team.Bonuses
	return m, nil
}

func (e *Engine) ceremonyStart(c *CeremonyRegistry, r *storage.Role, count int64) (any, error) {
	sec := (e.Sec() + 28800) % 86400
	if sec < e.Config.Constants.N("CERE_START_TIME") || sec >= e.Config.Constants.N("CERE_END_TIME") {
		return nil, Deny("ceremony opening hours")
	}
	limit, err := e.fixedValue(r, 67, e.Config.Constants.N("CERE_OPEN_LIMIT"))
	if err != nil {
		return nil, err
	}
	own, _ := e.ceremonyActiveCounts(c, r.ID)
	if own >= limit {
		return nil, Deny("active ceremony limit")
	}
	m, err := e.ceremonyMember(r, 1, true)
	if err != nil {
		return nil, err
	}
	title := e.Config.Get("Ceremony", e.Config.Get("LeaderTitle", m.TitleTid).N("type"))
	maxItems, err := e.fixedValue(r, 51, e.Config.Constants.N("CERE_USE_LIMIT"))
	if err != nil {
		return nil, err
	}
	if count < 1 || count > maxItems+title.N("ceremony_hour") {
		return nil, Deny("invalid ceremony duration")
	}
	bonus, err := e.fixedPropertyBonus(r, 44)
	if err != nil {
		return nil, err
	}
	baseIndex, ageIndex := -1, -1
	for i, row := range e.Config.Tables["LeaderAge"] {
		if row.N("tid") == e.Config.Constants.N("CERE_AWARD_ADD_AGE") {
			baseIndex = i
		}
		if row.N("tid") == m.LeaderAge {
			ageIndex = i
		}
	}
	if baseIndex < 0 || ageIndex < 0 {
		return nil, Deny("ceremony age configuration unavailable")
	}
	base := e.Config.Constants.N("CERE_BASE_COUNT") + int64(max(0, ageIndex-baseIndex))*e.Config.Constants.N("CERE_AWARD_ADD")
	rate := int64(math.Ceil(float64(base) * (1000 + float64(title.N("rate")) + bonus) / 1000))
	if rate <= 0 || count > 100 || rate > 1e9 {
		return nil, Deny("invalid ceremony yield")
	}
	if err := Spend(r, e.Config.Constants.N("CERE_USE_ITEM"), count); err != nil {
		return nil, err
	}
	c.NextID++
	room := &CeremonyRoom{ID: c.NextID, OwnerID: r.ID, UnionID: Get(r, 1052), Start: e.Sec(), End: e.Sec() + count*e.Config.Constants.N("CERE_PER_TIME"), Age: m.LeaderAge, Title: m.TitleTid, Bonus: int64(bonus), Rate: rate, Members: map[int64]CeremonyMember{1: m}, Records: []CeremonyRecord{}}
	c.Rooms[room.ID] = room
	room.Records = append(room.Records, CeremonyRecord{RoleID: r.ID, Time: e.Sec(), Type: 0, RoomID: room.ID, EndTime: room.End * 1000})
	r.Set(8109, Get(r, 8109)+1)
	return e.ceremonyView(room), nil
}

func (e *Engine) ceremonyJoin(c *CeremonyRegistry, r *storage.Role, roomID, index, target int64) (any, error) {
	room := c.Rooms[roomID]
	sec := (e.Sec() + 28800) % 86400
	if room == nil || room.Finished || sec < e.Config.Constants.N("CERE_START_TIME") || sec >= e.Config.Constants.N("CERE_JOIN_END_TIME") {
		return nil, Deny("ceremony observation unavailable")
	}
	if index < 2 || index > e.Config.Constants.N("CERE_MAX_MEMBER") {
		return nil, Deny("invalid ceremony seat")
	}
	for _, m := range room.Members {
		if m.RoleID == r.ID {
			return nil, Deny("already in this ceremony")
		}
	}
	_, joined := e.ceremonyActiveCounts(c, r.ID)
	limit, err := e.fixedValue(r, 68, e.Config.Constants.N("CERE_JOIN_LIMIT"))
	if err != nil {
		return nil, err
	}
	if joined >= limit {
		return nil, Deny("active observation limit")
	}
	old, occupied := room.Members[index]
	if target != old.RoleID {
		return nil, Deny("ceremony seat changed")
	}
	if occupied && e.Sec()-old.JoinTime < e.Config.Constants.N("CERE_PROTECT_TIME") {
		return map[string]any{"protect": true}, nil
	}
	m, err := e.ceremonyMember(r, index, false)
	if err != nil {
		return nil, err
	}
	win, kind := true, int64(0)
	var report any
	if occupied {
		a, b := e.Config.Get("LeaderTitle", m.TitleTid).N("type"), e.Config.Get("LeaderTitle", old.TitleTid).N("type")
		switch {
		case a != b:
			win = a > b
		case m.LeaderAge != old.LeaderAge:
			kind = 1
			win = m.LeaderAge > old.LeaderAge
		default:
			kind = 2
			if len(m.Team.Giants) == 0 || len(old.Team.Giants) == 0 {
				return nil, Deny("deploy giants before equal-rank seat challenge")
			}
			m.Team.Bonuses, old.Team.Bonuses = m.Bonuses, old.Bonuses
			res, err := battle.Run(e.Config, m.Team, old.Team, r.ID^old.RoleID^e.Sec())
			if err != nil {
				return nil, err
			}
			win = res.Win
			report = res
		}
		record := CeremonyRecord{RoleID: r.ID, TargetID: old.RoleID, Time: e.Sec(), Type: 3, RoomID: room.ID, EndTime: room.End * 1000}
		if win {
			record.Type = 1
		}
		room.Records = append([]CeremonyRecord{record}, room.Records...)
		record.Time *= 1000 // DefendRecord client divides milliseconds; dynamic records use seconds.
		c.Defends[old.RoleID] = append([]CeremonyRecord{record}, c.Defends[old.RoleID]...)
		limit := int(e.Config.Constants.N("CERE_RECORD_LIMIT"))
		if limit < 1 {
			limit = 10
		}
		if len(room.Records) > limit {
			room.Records = room.Records[:limit]
		}
		if len(c.Defends[old.RoleID]) > limit {
			c.Defends[old.RoleID] = c.Defends[old.RoleID][:limit]
		}
		if c.Enemies[old.RoleID] == nil {
			c.Enemies[old.RoleID] = map[int64]int64{}
		}
		c.Enemies[old.RoleID][r.ID] = e.Sec()
	}
	if win {
		if occupied {
			e.ceremonyReceipt(c, room, old, e.Sec(), r.ID)
		} else {
			room.Records = append([]CeremonyRecord{{RoleID: r.ID, Time: e.Sec(), Type: 2, RoomID: room.ID, EndTime: room.End * 1000}}, room.Records...)
		}
		room.Members[index] = m
		r.Set(9109, Get(r, 9109)+1)
	}
	out := map[string]any{"win": win, "type": kind, "protect": false}
	if win && occupied {
		out["kickId"] = old.RoleID
	}
	if report != nil {
		out["fightReport"] = report
	}
	return out, nil
}

func (e *Engine) CeremonyDraw(r *storage.Role) (any, error) {
	count, cost := int64(1), e.Config.Constants.N("CERE_DRAW_SINGLE_COUNT")
	if Get(r, 6109) != 0 {
		if err := e.Require(r, e.Config.Get("Mod", 2034)["unlock_con"], 0); err != nil {
			return nil, err
		}
		count = 10
		cost = e.Config.Constants.N("CERE_DRAW_TEN_COUNT")
	} else {
		first := e.Config.Constants.A("CERE_DRAW_FIRST_N_COST")
		n := Get(r, 7109)
		if n >= 0 && n < int64(len(first)) {
			cost = gameconfig.Number(first[n])
		}
	}
	if cost <= 0 {
		return nil, Deny("invalid ceremony draw cost")
	}
	if err := Spend(r, e.Config.Constants.N("CERE_DRAW_COST_ITEM"), cost); err != nil {
		return nil, err
	}
	total := int64(0)
	for _, row := range e.Config.Tables["CeremonyDraw"] {
		total += row.N("weight")
	}
	if total <= 0 {
		return nil, Deny("ceremony draw configuration unavailable")
	}
	ids := []int64{}
	for i := int64(0); i < count; i++ {
		roll, err := rand.Int(rand.Reader, big.NewInt(total))
		if err != nil {
			return nil, err
		}
		n := roll.Int64()
		for _, row := range e.Config.Tables["CeremonyDraw"] {
			n -= row.N("weight")
			if n < 0 {
				if err := e.Grant(r, NewAward(), row.N("award"), row.N("count")); err != nil {
					return nil, err
				}
				ids = append(ids, row.N("tid"))
				break
			}
		}
	}
	r.Set(7109, Get(r, 7109)+count)
	return ids, nil
}

func (e *Engine) CeremonyCommand(shared, r *storage.Role, op string, args map[string]any) (any, error) {
	if Get(r, Key(2004, 168)) == 0 {
		return nil, Deny("ceremony locked")
	}
	e.CeremonyDaily(r)
	c, err := readCeremonies(shared)
	if err != nil {
		return nil, err
	}
	e.settleCeremonies(c)
	roomID := gameconfig.Number(args["roomId"])
	var out any = map[string]any{}
	switch op {
	case "start":
		out, err = e.ceremonyStart(c, r, gameconfig.Number(args["itemCount"]))
	case "join":
		out, err = e.ceremonyJoin(c, r, roomID, gameconfig.Number(args["index"]), gameconfig.Number(args["targetId"]))
	case "draw":
		out, err = e.CeremonyDraw(r)
	case "gainAdAward":
		if Get(r, 1109) >= e.Config.Constants.N("CERE_AD_COUNT") {
			return nil, Deny("ceremony daily ad limit")
		}
		a := NewAward()
		err = e.Grant(r, a, e.Config.Constants.N("CERE_AD_REWARD"), e.Config.Constants.N("CERE_AD_REWARD_COUNT"))
		if err == nil {
			r.Set(1109, Get(r, 1109)+1)
			r.Set(2109, e.Sec())
			out = a
		}
	case "getRoomInfo":
		room := c.Rooms[roomID]
		if room == nil || room.Finished {
			return nil, Deny("ceremony room ended")
		}
		out = e.ceremonyView(room)
	case "getRoomList":
		ids := []int64{}
		last := gameconfig.Number(args["lastId"])
		prev, _ := args["prev"].(bool)
		union, _ := args["sameUnion"].(bool)
		free, _ := args["free"].(bool)
		mine, _ := args["getMyCeremony"].(bool)
		for id, room := range c.Rooms {
			if room.Finished {
				continue
			}
			if last > 0 && ((prev && id >= last) || (!prev && id <= last)) {
				continue
			}
			if union && (Get(r, 1052) == 0 || room.UnionID != Get(r, 1052)) {
				continue
			}
			if free && len(room.Members) >= int(e.Config.Constants.N("CERE_MAX_MEMBER")) {
				continue
			}
			if !mine && room.OwnerID == r.ID {
				continue
			}
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			if prev {
				return ids[i] > ids[j]
			}
			return ids[i] < ids[j]
		})
		limit := int(e.Config.Constants.N("CERE_CLIENT_SHOW_NUM"))
		if limit < 1 {
			limit = 10
		}
		if len(ids) > limit {
			ids = ids[:limit]
		}
		rooms := []any{}
		for _, id := range ids {
			rooms = append(rooms, e.ceremonyView(c.Rooms[id]))
		}
		out = map[string]any{"roomInfos": rooms}
	case "getRecord":
		room := c.Rooms[roomID]
		if room == nil {
			return nil, Deny("ceremony room unavailable")
		}
		out = append([]CeremonyRecord{}, room.Records...)
	case "getDefendRecord":
		out = append([]CeremonyRecord{}, c.Defends[r.ID]...)
	case "getEnemies":
		enemies := map[int64]int64{}
		for id, stamp := range c.Enemies[r.ID] {
			if e.Sec()-stamp < e.Config.Constants.N("CERE_ENEMY_DURATION") {
				enemies[id] = stamp
			}
		}
		c.Enemies[r.ID] = enemies
		out = enemies
	case "settle":
		items := []any{}
		for _, receipt := range c.Pending[r.ID] {
			if receipt.Count <= 0 {
				continue
			}
			a := NewAward()
			if err = e.Grant(r, a, e.Config.Constants.N("CERE_AWARD_ITEM"), receipt.Count); err != nil {
				return nil, err
			}
			r.Set(3109, Get(r, 3109)+receipt.Count)
			items = append(items, map[string]any{"awardData": a, "owner": receipt.Owner, "sec": receipt.Sec, "kickId": receipt.KickID})
		}
		delete(c.Pending, r.ID)
		out = items
	default:
		return nil, Deny("unknown ceremony operation")
	}
	if err != nil {
		return nil, err
	}
	e.projectCeremony(r, c)
	if err = writePrivate(shared, "ceremonies", c); err != nil {
		return nil, err
	}
	return out, nil
}
