package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

// Matches are owned by one role and durable across reconnects. Opponents are
// explicitly local robots; rankings and rewards never accept client results.
type HorsePlayer struct {
	PlayerID int64           `json:"playerId" msgpack:"playerId"`
	TrackID  int64           `json:"trackId" msgpack:"trackId"`
	ServerID int64           `json:"serverId" msgpack:"serverId"`
	Bot      bool            `json:"bot" msgpack:"bot"`
	JoinTime int64           `json:"joinTime" msgpack:"joinTime"`
	Assigned map[int64]int64 `json:"assignedHorses" msgpack:"assignedHorses"`
	Slots    []int64         `json:"initHorseSlot" msgpack:"initHorseSlot"`
	Exp      int64           `json:"exp" msgpack:"exp"`
	Wins     int64           `json:"winNum" msgpack:"winNum"`
}
type HorseEvent struct {
	Skill  int64 `json:"skillTid" msgpack:"skillTid"`
	Caster int64 `json:"casterPlayerId" msgpack:"casterPlayerId"`
	Start  int64 `json:"startFrame" msgpack:"startFrame"`
	End    int64 `json:"endFrame" msgpack:"endFrame"`
	Effect int64 `json:"skillEffect" msgpack:"skillEffect"`
	Value  int64 `json:"value" msgpack:"value"`
}
type HorseRelease struct {
	Skill int64 `json:"skillTid" msgpack:"skillTid"`
	Start int64 `json:"startTime" msgpack:"startTime"`
	End   int64 `json:"endTime" msgpack:"endTime"`
}
type HorseRunner struct {
	Round      int64          `json:"roundId" msgpack:"roundId"`
	Player     int64          `json:"playerId" msgpack:"playerId"`
	Server     int64          `json:"serverId" msgpack:"serverId"`
	Type       int64          `json:"typeTid" msgpack:"typeTid"`
	Speed      int64          `json:"baseSpeed" msgpack:"baseSpeed"`
	Slots      int64          `json:"slotCount" msgpack:"slotCount"`
	Events     []HorseEvent   `json:"events" msgpack:"events"`
	Releases   []HorseRelease `json:"releaseSkillLog" msgpack:"releaseSkillLog"`
	Position   float64        `json:"position" msgpack:"position"`
	Frame      int64          `json:"lastUpdatedFrame" msgpack:"lastUpdatedFrame"`
	FinishTime int64          `json:"finishTimeMs" msgpack:"finishTimeMs"`
	Finish     bool           `json:"finish" msgpack:"finish"`
	VIP        bool           `json:"vip" msgpack:"vip"`
}
type HorseRank struct {
	Player   int64   `json:"playerId" msgpack:"playerId"`
	Ranking  int64   `json:"ranking" msgpack:"ranking"`
	Time     int64   `json:"finishTime" msgpack:"finishTime"`
	Start    int64   `json:"startTime" msgpack:"startTime"`
	Horse    int64   `json:"horseTypeTid" msgpack:"horseTypeTid"`
	Position float64 `json:"position" msgpack:"position"`
}
type HorseMatch struct {
	Refreshes  map[string]bool        `json:"refreshes,omitempty" msgpack:"-"`
	Activity   int64                  `json:"activityId,omitempty" msgpack:"activityId,omitempty"`
	ID         int64                  `json:"matchId" msgpack:"matchId"`
	Created    int64                  `json:"createTime" msgpack:"createTime"`
	Multi      int64                  `json:"multi" msgpack:"multi"`
	Players    []*HorsePlayer         `json:"players" msgpack:"players"`
	SelectEnd  int64                  `json:"endSelectHorseTime" msgpack:"endSelectHorseTime"`
	Round      int64                  `json:"roundIndex" msgpack:"roundIndex"`
	Started    bool                   `json:"started" msgpack:"started"`
	Finished   bool                   `json:"finished" msgpack:"finished"`
	Start      int64                  `json:"startTime" msgpack:"startTime"`
	StartFrame int64                  `json:"startFrame" msgpack:"startFrame"`
	FrameMs    int64                  `json:"frameMs" msgpack:"frameMs"`
	Horses     map[int64]*HorseRunner `json:"horses" msgpack:"horses"`
	Logs       []HorseEvent           `json:"skillLogs" msgpack:"skillLogs"`
	FinishMap  map[int64]int64        `json:"finishMap" msgpack:"finishMap"`
	Result     map[int64][]HorseRank  `json:"result" msgpack:"result"`
	Claimed    bool                   `json:"claimed" msgpack:"claimed"`
}

func (e *Engine) HorseDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if previous, ok := state(r)["horse:day"]; !ok || previous < day {
		state(r)["horse:day"] = day
		r.Set(8302, 0)
		e.resetTaskLibrary(r, 301, true)
		r.Set(Key(26010, 601), 0)
	}
	e.resetTaskLibrary(r, 302, false)
}
func (e *Engine) HorseNew(r *storage.Role, multi int64) (*HorseMatch, error) {
	if Get(r, Key(2004, 8006)) == 0 {
		return nil, Deny("horse racing locked")
	}
	e.HorseDaily(r)
	old, err := readPrivate[HorseMatch](r, "horse:match")
	if err != nil {
		return nil, err
	}
	if old.ID != 0 && !old.Claimed && e.Sec()*1000-old.Created < 600000 {
		if old.Multi == multi {
			return &old, nil
		}
		return nil, Deny("finish current race first")
	}
	if multi != 0 && multi != 4 && multi != -1 {
		arena := e.Config.Get("HorseRaceArena", multi)
		if arena == nil {
			return nil, Deny("invalid arena")
		}
		var level int64
		for _, row := range e.Config.Tables["HorseRaceLev"] {
			if row.N("exp") <= Get(r, 5302) {
				level = max(level, row.N("tid"))
			}
		}
		if level < arena.N("unlock_lv") {
			return nil, Deny("arena level locked")
		}
		if err := Spend(r, arena.N("cost_item"), arena.N("cost_count")); err != nil {
			return nil, err
		}
	}
	state(r)["horse:sequence"]++
	m := &HorseMatch{ID: state(r)["horse:sequence"], Created: e.Sec() * 1000, Multi: multi, SelectEnd: e.Sec()*1000 + 19000, Players: []*HorsePlayer{}, FrameMs: 100, Horses: map[int64]*HorseRunner{}, Logs: []HorseEvent{}, FinishMap: map[int64]int64{}, Result: map[int64][]HorseRank{}}
	for i := int64(0); i < 4; i++ {
		id := i
		if i == 0 {
			id = r.ID
		}
		serverID := e.ServerID()
		if i == 0 && Get(r, 1061) > 0 {
			serverID = Get(r, 1061)
		}
		p := &HorsePlayer{PlayerID: id, TrackID: i, ServerID: serverID, Bot: i != 0, JoinTime: m.Created, Assigned: map[int64]int64{}, Slots: []int64{1, 1, 2, 2, 3, 3, 4, 5}, Exp: Get(r, 5302), Wins: Get(r, 6302)}
		m.Players = append(m.Players, p)
	}
	r.Set(11302, m.ID)
	r.Set(12302, m.Created)
	return m, writePrivate(r, "horse:match", m)
}
func (e *Engine) horseSelect(m *HorseMatch, p *HorsePlayer, tid int64) error {
	row := e.Config.Get("Horse", tid)
	if row == nil || m.Start != 0 || m.Finished {
		return Deny("horse selection unavailable")
	}
	if existing := p.Assigned[m.Round]; existing != 0 {
		if existing == tid {
			return nil
		}
		return Deny("horse already selected")
	}
	for _, old := range p.Assigned {
		if old == tid {
			return Deny("horse already used in this match")
		}
	}
	p.Assigned[m.Round] = tid
	m.Horses[p.PlayerID] = &HorseRunner{Round: m.Round, Player: p.PlayerID, Server: 1, Type: tid, Speed: row.N("base_speed"), Slots: row.N("slot"), Events: []HorseEvent{}, Releases: []HorseRelease{}, Position: float64(row.N("position")), FinishTime: 9007199254740991}
	return nil
}
func (e *Engine) horseAISelect(m *HorseMatch, all bool) error {
	for _, p := range m.Players {
		if !p.Bot && !all {
			continue
		}
		if p.Assigned[m.Round] != 0 {
			continue
		}
		for i := int64(0); i < 3; i++ {
			tid := (i+p.TrackID+m.Round)%3 + 1
			used := false
			for _, old := range p.Assigned {
				used = used || old == tid
			}
			if !used {
				if err := e.horseSelect(m, p, tid); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}
func (e *Engine) horseStart(m *HorseMatch) error {
	if m.Start != 0 {
		return nil
	}
	if len(m.Horses) != 4 {
		return Deny("all players must select horses")
	}
	m.Start = e.Sec()*1000 + 5500
	for _, p := range m.Players {
		p.Slots = []int64{1, 1, 2, 2, 3, 3, 4, 5}
		p.Slots = p.Slots[:m.Horses[p.PlayerID].Slots]
	}
	return nil
}

// Advance in the client configuration's 100 ms frames. A match has at most
// 600 frames per round, bounding work even after a long disconnected interval.
func (e *Engine) horseAdvance(m *HorseMatch) {
	if m.Start == 0 || m.Finished || e.Sec()*1000 < m.Start {
		return
	}
	m.Started = true
	frame := min(int64(600), (e.Sec()*1000-m.Start)/m.FrameMs)
	for f := m.StartFrame; f < frame; f++ {
		for _, h := range m.Horses {
			if h.Finish {
				continue
			}
			positive, negative, tongue := float64(0), float64(0), float64(0)
			for _, ev := range h.Events {
				if ev.Start <= f && f < ev.End {
					switch ev.Effect {
					case 1:
						positive += float64(ev.Value) / 100
					case 2, 3:
						negative += float64(ev.Value) / 100
					case 5:
						tongue += float64(ev.Value)
					}
				}
			}
			speed := float64(h.Speed) * (1 + positive) * math.Max(.05, 1-math.Abs(negative))
			left := float64(e.Config.Constants.N("HORSE_LAP_LENGTH")) - h.Position - tongue
			if left <= speed*.1 {
				h.Finish = true
				h.FinishTime = m.Start + f*100 + int64(math.Ceil(math.Max(0, left)/speed*1000))
				m.FinishMap[h.Player] = h.FinishTime
			}
			h.Position = math.Min(float64(e.Config.Constants.N("HORSE_LAP_LENGTH")), h.Position+speed*.1)
			h.Frame = f + 1
		}
	}
	m.StartFrame = frame
	earliest := int64(9007199254740991)
	all := true
	for _, h := range m.Horses {
		earliest = min(earliest, h.FinishTime)
		all = all && h.Finish
	}
	if all || frame >= 600 || e.Sec()*1000 >= earliest+e.Config.Constants.N("HORSEGO_COUNT") {
		ranks := []HorseRank{}
		for _, h := range m.Horses {
			h.Finish = true
			ranks = append(ranks, HorseRank{Player: h.Player, Time: h.FinishTime, Start: m.Start, Horse: h.Type, Position: h.Position})
		}
		sort.Slice(ranks, func(i, j int) bool {
			a, b := ranks[i], ranks[j]
			if a.Time != b.Time {
				return a.Time < b.Time
			}
			if a.Position != b.Position {
				return a.Position > b.Position
			}
			return a.Player < b.Player
		})
		for i := range ranks {
			ranks[i].Ranking = int64(i)
		}
		m.Result[m.Round] = ranks
		m.Finished = true
		m.SelectEnd = e.Sec()*1000 + 19000
	}
}
func (e *Engine) HorseLevelReward(r *storage.Role, level int64) (*Award, error) {
	row := e.Config.Get("HorseRaceLev", level)
	if row == nil || Get(r, 5302) < row.N("exp") || Get(r, Key(10302, level)) > 0 {
		return nil, Deny("horse level reward unavailable")
	}
	a := NewAward()
	reward, _ := row["reward"].(string)
	if err := e.horseGrantString(r, a, reward); err != nil {
		return nil, err
	}
	r.Set(Key(10302, level), 1)
	return a, nil
}
func (e *Engine) horseGrantString(r *storage.Role, a *Award, rewards string) error {
	for _, v := range strings.Split(rewards, "|") {
		pair := strings.Split(v, "=")
		if len(pair) != 2 {
			return Deny("invalid configured horse reward")
		}
		id, err := strconv.ParseInt(pair[0], 10, 64)
		if err != nil {
			return err
		}
		count, err := strconv.ParseInt(pair[1], 10, 64)
		if err != nil {
			return err
		}
		if err = e.Grant(r, a, id, count); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) HorseReward(r *storage.Role, m *HorseMatch) (*Award, error) {
	if len(m.Result) != 3 || !m.Finished || m.Claimed {
		return nil, Deny("race reward unavailable")
	}
	a := NewAward()
	score := map[int64]int64{}
	points := []int64{5, 3, 2, 1}
	for _, list := range m.Result {
		for _, v := range list {
			score[v.Player] += points[v.Ranking]
		}
	}
	ids := []int64{}
	for id := range score {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if score[ids[i]] != score[ids[j]] {
			return score[ids[i]] > score[ids[j]]
		}
		return ids[i] < ids[j]
	})
	rank := 0
	for i, id := range ids {
		if id == r.ID {
			rank = i
		}
	}
	if m.Multi >= 1 && m.Multi <= 3 {
		exp, rew := "", ""
		prefix := fmt.Sprintf("%d:", m.Multi)
		for _, v := range strings.Split(fmt.Sprint(e.Config.Constants["HORSEGO_LOCAL_EXP"]), ",") {
			if strings.HasPrefix(v, prefix) {
				exp = strings.TrimPrefix(v, prefix)
			}
		}
		for _, v := range strings.Split(fmt.Sprint(e.Config.Constants["HORSEGO_LOCAL_REWARD"]), ",") {
			if strings.HasPrefix(v, prefix) {
				rew = strings.TrimPrefix(v, prefix)
			}
		}
		exps, rews := strings.Split(exp, "|"), strings.Split(rew, ";")
		if len(exps) != 4 || len(rews) != 4 {
			return nil, Deny("horse rewards not configured")
		}
		n, err := strconv.ParseInt(exps[rank], 10, 64)
		if err != nil {
			return nil, err
		}
		if err = e.horseGrantString(r, a, rews[rank]); err != nil {
			return nil, err
		}
		r.Set(5302, Get(r, 5302)+n)
	}
	if m.Multi == -1 {
		if err := e.Grant(r, a, 168001, specialActivities.HorseEventRewards[rank]); err != nil {
			return nil, err
		}
		r.Set(5302, Get(r, 5302)+specialActivities.HorseEventRewards[rank])
		if current, _, _ := e.horseActivityWeek(); current == m.Activity {
			state(r)["horse:activity-score"] += score[r.ID]
		}
		r.Set(2302, 0)
		r.Set(3302, 0)
	}
	r.Set(8302, Get(r, 8302)+1)
	r.Set(14302, Get(r, 14302)+1)
	if rank == 0 {
		r.Set(6302, Get(r, 6302)+1)
	}
	m.Claimed = true
	r.Set(11302, 0)
	r.Set(12302, 0)
	return a, writePrivate(r, "horse:match", m)
}

type HorsePush struct {
	Code int64
	Data any
}

func (e *Engine) HorseCommand(r *storage.Role, op string, args map[string]int64) (any, []HorsePush, error) {
	if Get(r, Key(2004, 8006)) == 0 {
		return nil, nil, Deny("horse racing locked")
	}
	e.HorseDaily(r)
	if op == "startGuide" || op == "match" {
		multi := args["multi"]
		if multi < 0 || multi > 4 {
			return nil, nil, Deny("invalid solo arena")
		}
		if op == "startGuide" {
			multi = 0
		}
		m, err := e.HorseNew(r, multi)
		if err != nil {
			return nil, nil, err
		}
		pushes := []HorsePush{}
		if op == "match" {
			pushes = append(pushes, HorsePush{5174101, m})
		}
		return m, pushes, nil
	}
	if op == "getLevelReward" {
		a, err := e.HorseLevelReward(r, args["level"])
		return a, nil, err
	}
	m, err := readPrivate[HorseMatch](r, "horse:match")
	if err != nil {
		return nil, nil, err
	}
	if op == "enter" {
		return map[string]any{"roomInfo": nil, "matchInfo": m}, nil, nil
	}
	if op == "cancelMatch" {
		return map[string]any{}, nil, nil
	}
	if m.ID == 0 || m.ID != args["matchId"] || args["activityId"] != m.Activity {
		return nil, nil, Deny("race does not belong to this role")
	}
	e.horseAdvance(&m)
	if op == "endRaceGame" && args["roundIndex"] < m.Round && len(m.Result[args["roundIndex"]]) == 4 {
		return true, []HorsePush{{5174003, map[string]any{"result": m.Result, "endSelectHorseTime": m.SelectEnd}}}, writePrivate(r, "horse:match", &m)
	}
	push := []HorsePush{}
	var data any = map[string]any{}
	if op == "confirm" {
		if args["playerId"] != 0 && args["playerId"] != r.ID {
			return nil, nil, Deny("invalid race player")
		}
		return data, nil, nil
	}
	if op == "getReward" {
		a, err := e.HorseReward(r, &m)
		return map[string]any{"awardData": a}, nil, err
	}
	round := args["roundIndex"]
	if op == "getRanking" {
		return map[string]any{"result": m.Result}, nil, nil
	}
	if op != "getAllGameInfo" && round != m.Round {
		if round == m.Round+1 && m.Finished && round < 3 {
			m.Round = round
			m.Start = 0
			m.StartFrame = 0
			m.Started = false
			m.Finished = false
			m.SelectEnd = e.Sec()*1000 + 19000
			m.Horses = map[int64]*HorseRunner{}
			m.Logs = []HorseEvent{}
			m.FinishMap = map[int64]int64{}
		} else {
			return nil, nil, Deny("invalid race round")
		}
	}
	switch op {
	case "selectHorse":
		var player *HorsePlayer
		for _, candidate := range m.Players {
			if candidate.PlayerID == r.ID {
				player = candidate
				break
			}
		}
		if player == nil {
			return nil, nil, Deny("player not in race")
		}
		if err = e.horseSelect(&m, player, args["horseTypeTid"]); err != nil {
			return nil, nil, err
		}
		push = append(push, HorsePush{5174018, m.Horses[r.ID]})
	case "aiSelectHorse":
		if err = e.horseAISelect(&m, false); err != nil {
			return nil, nil, err
		}
		for _, p := range m.Players {
			if p.Bot {
				push = append(push, HorsePush{5174018, m.Horses[p.PlayerID]})
			}
		}
	case "startRound":
		if err = e.horseStart(&m); err != nil {
			return nil, nil, err
		}
		all := []*HorseRunner{}
		for _, p := range m.Players {
			all = append(all, m.Horses[p.PlayerID])
		}
		push = append(push, HorsePush{5174004, map[string]any{"allHorse": all, "startRoundTime": m.Start}})
	case "getSelectHorseInfo":
		all := []*HorseRunner{}
		for _, p := range m.Players {
			if h := m.Horses[p.PlayerID]; h != nil {
				all = append(all, h)
			}
		}
		data = map[string]any{"info": all}
	case "getAllGameInfo":
		if m.Start == 0 && e.Sec()*1000 >= m.SelectEnd {
			if err = e.horseAISelect(&m, true); err != nil {
				return nil, nil, err
			}
			if err = e.horseStart(&m); err != nil {
				return nil, nil, err
			}
		}
		data = &m
	case "endRaceGame":
		if !m.Finished {
			return nil, nil, Deny("race has not finished")
		}
		push = append(push, HorsePush{5174003, map[string]any{"result": m.Result, "endSelectHorseTime": m.SelectEnd}})
		data = true
		if m.Round == 2 && (m.Multi == 0 || m.Multi == 4) && !m.Claimed {
			if _, err = e.HorseReward(r, &m); err != nil {
				return nil, nil, err
			}
		}
	case "AiReleaseSkill":
		// Bot casts use the same charge, slot, effect and immunity validation as
		// player casts. Their private slot updates must not overwrite the human UI.
		if m.Started && !m.Finished {
			for _, bot := range m.Players {
				if !bot.Bot || len(bot.Slots) == 0 {
					continue
				}
				h := m.Horses[bot.PlayerID]
				if h == nil || h.Finish {
					continue
				}
				if len(h.Releases) > 0 && e.Sec()*1000-h.Releases[len(h.Releases)-1].Start < 3000 {
					continue
				}
				last := int64(0)
				for last+1 < int64(len(bot.Slots)) && last < 5 && bot.Slots[last+1] == bot.Slots[0] {
					last++
				}
				var casts []HorsePush
				if err := e.horseRelease(&m, bot.PlayerID, 0, last, &casts); err != nil {
					if !IsRefusal(err) {
						return nil, nil, err
					}
					continue
				}
				for _, cast := range casts {
					if cast.Code != 5174002 {
						push = append(push, cast)
					}
				}
			}
		}
		all := []any{}
		for _, p := range m.Players {
			if h := m.Horses[p.PlayerID]; h != nil {
				all = append(all, map[string]any{"playerId": h.Player, "frame": h.Frame, "position": h.Position, "activeSkills": h.Events})
			}
		}
		push = append(push, HorsePush{5174001, all})
	case "releaseSkill":
		if err = e.horseRelease(&m, r.ID, args["slotStartIndex"], args["slotEndIndex"], &push); err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, Deny("unknown horse command")
	}
	return data, push, writePrivate(r, "horse:match", &m)
}

func (e *Engine) horseRelease(m *HorseMatch, player, first, last int64, push *[]HorsePush) error {
	h := m.Horses[player]
	if h == nil || !m.Started || m.Finished || h.Finish {
		return Deny("race is not running")
	}
	var p *HorsePlayer
	for _, v := range m.Players {
		if v.PlayerID == player {
			p = v
		}
	}
	if p == nil || first < 0 || last < first || last >= int64(len(p.Slots)) || last-first >= 6 {
		return Deny("invalid skill slots")
	}
	effect := p.Slots[first]
	for i := first; i <= last; i++ {
		if p.Slots[i] != effect {
			return Deny("skill slots must match")
		}
	}
	now := e.Sec() * 1000
	// Replay charge refill and consumption from durable server timestamps.
	charges, lastCharge := int64(0), m.Start
	for _, log := range h.Releases {
		if charges >= 2 {
			lastCharge = log.Start
		} else {
			n := (log.Start - lastCharge) / 3000
			charges = min(2, charges+n)
			lastCharge += n * 3000
		}
		charges--
		if e.Config.Get("HorseSkill", log.Skill).N("skill_effect") == effect && log.End >= now {
			return Deny("skill is still active")
		}
	}
	charges = min(2, charges+(now-lastCharge)/3000)
	if charges <= 0 {
		return Deny("skill is recharging")
	}
	var row gameconfig.Row
	for _, v := range e.Config.Tables["HorseSkill"] {
		if v.N("skill_effect") == effect && v.N("lv") == last-first+1 {
			row = v
			break
		}
	}
	if row == nil {
		return Deny("invalid configured horse skill")
	}
	ev := HorseEvent{row.N("tid"), player, m.StartFrame, m.StartFrame + row.N("time")/100, effect, row.N("value")}
	targets := []*HorseRunner{h}
	targetID := player
	if effect == 2 {
		targets = nil
		for _, v := range m.Horses {
			if v.Player != player && !v.Finish {
				targets = append(targets, v)
			}
		}
	}
	if effect == 3 {
		targets = nil
		for _, v := range m.Horses {
			if v.Player != player && !v.Finish && (len(targets) == 0 || targets[0].Position < v.Position) {
				targets = []*HorseRunner{v}
			}
		}
		if len(targets) > 0 {
			targetID = targets[0].Player
		}
	}
	for _, target := range targets {
		immune := false
		if effect == 2 || effect == 3 {
			for _, active := range target.Events {
				if active.Effect == 4 && active.Start <= m.StartFrame && active.End > m.StartFrame {
					immune = true
				}
			}
		}
		if !immune {
			target.Events = append(target.Events, ev)
		}
	}
	h.Releases = append(h.Releases, HorseRelease{row.N("tid"), now, now + row.N("time")})
	m.Logs = append(m.Logs, ev)
	slots := append([]int64{}, p.Slots[:first]...)
	slots = append(slots, p.Slots[last+1:]...)
	for len(slots) < len(p.Slots) {
		slots = append(slots, (m.ID+int64(len(m.Logs))+int64(len(slots)))%5+1)
	}
	p.Slots = slots
	*push = append(*push, HorsePush{5174002, slots}, HorsePush{5174005, map[string]any{"skillTid": ev.Skill, "casterPlayerId": player, "targetPlayerId": targetID, "startFrame": ev.Start, "endFrame": ev.End, "skillEffect": ev.Effect, "value": ev.Value}})
	return nil
}
