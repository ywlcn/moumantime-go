package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"time"
)

// Local simulation ledger. UTC+8 calendar months and reward tiers are server
// compatibility rules, not recovered production schedules or reward tables.
const unionHonorLedgerKey = "union:honor:simulation:v1"

type HonorStanding struct {
	UnionID       int64                 `json:"unionId"`
	ServerID      int64                 `json:"serverId"`
	Honor         int64                 `json:"honor"`
	TotalHonor    int64                 `json:"totalHonor"`
	Master        int64                 `json:"master"`
	Name          string                `json:"name"`
	Flag          int64                 `json:"flag"`
	Trophies      map[int64]int64       `json:"trophies"`
	TotalTrophies map[int64]int64       `json:"totalTrophies"`
	Members       map[int64]UnionMember `json:"members"`
}
type HonorArchive struct {
	Month  int64
	Rows   []*HonorStanding
	Claims map[int64]bool
}
type HonorLedger struct {
	Month        int64
	Guilds       map[int64]*HonorStanding
	Previous     *HonorArchive
	Events       map[string]string
	Celebrations map[int64]*HonorCelebration
	Opened       map[string]bool
	NextPacket   int64
}

func honorMonth(sec int64) int64 {
	t := time.Unix(sec, 0).UTC().Add(8 * time.Hour)
	return int64(t.Year()*100 + int(t.Month()))
}
func honorPreviousMonth(sec int64) int64 {
	t := time.Unix(sec, 0).UTC().Add(8 * time.Hour)
	t = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	return int64(t.Year()*100 + int(t.Month()))
}
func (e *Engine) honorLedger(shared *storage.Role) (*HonorLedger, error) {
	h, err := readPrivate[*HonorLedger](shared, unionHonorLedgerKey)
	if err != nil {
		return nil, err
	}
	if h == nil {
		h = &HonorLedger{}
	}
	if h.Guilds == nil {
		h.Guilds = map[int64]*HonorStanding{}
	}
	if h.Events == nil {
		h.Events = map[string]string{}
	}
	if h.Celebrations == nil {
		h.Celebrations = map[int64]*HonorCelebration{}
	}
	if h.Opened == nil {
		h.Opened = map[string]bool{}
	}
	for _, g := range h.Guilds {
		if _, err := e.honorCheckedScore(g, true); err != nil {
			return nil, err
		}
		if _, err := e.honorCheckedScore(g, false); err != nil {
			return nil, err
		}
	}
	if h.Previous != nil {
		for _, g := range h.Previous.Rows {
			if _, err := e.honorCheckedScore(g, false); err != nil {
				return nil, err
			}
		}
	}
	month := honorMonth(e.Sec())
	if h.Month != 0 && h.Month != month {
		// Freeze data and eligibility before resetting current counters. A skipped
		// calendar month is genuinely empty, never mislabeled as the previous month.
		rows := []*HonorStanding{}
		if h.Month == honorPreviousMonth(e.Sec()) {
			for _, g := range h.Guilds {
				copy := *g
				copy.Trophies = map[int64]int64{}
				for k, v := range g.Trophies {
					copy.Trophies[k] = v
				}
				copy.Members = map[int64]UnionMember{}
				for k, v := range g.Members {
					copy.Members[k] = v
				}
				rows = append(rows, &copy)
			}
		}
		h.Previous = &HonorArchive{Month: honorPreviousMonth(e.Sec()), Rows: rows, Claims: map[int64]bool{}}
		for _, g := range h.Guilds {
			g.Honor = 0
			g.Trophies = map[int64]int64{}
			g.Members = map[int64]UnionMember{}
		}
	}
	h.Month = month
	return h, nil
}
func (e *Engine) honorCheckedScore(g *HonorStanding, total bool) (int64, error) {
	const limit int64 = 9007199254740991
	if g == nil {
		return 0, Deny("invalid honor standing")
	}
	score, ts := g.Honor, g.Trophies
	if total {
		score, ts = g.TotalHonor, g.TotalTrophies
	}
	if score < 0 || score > limit {
		return 0, Deny("invalid honor standing score")
	}
	for id, n := range ts {
		weight := e.Config.Get("TrophyType", e.Config.Get("Trophy", id).N("type")).N("score")
		if n < 0 || weight <= 0 || n > (limit-score)/weight {
			return 0, Deny("honor standing trophy overflow")
		}
		score += n * weight
	}
	return score, nil
}
func (e *Engine) honorStandingScore(g *HonorStanding, total bool) int64 {
	score, ts := g.Honor, g.Trophies
	if total {
		score, ts = g.TotalHonor, g.TotalTrophies
	}
	for id, n := range ts {
		score += n * e.Config.Get("TrophyType", e.Config.Get("Trophy", id).N("type")).N("score")
	}
	return score
}
func (e *Engine) honorWire(g *HonorStanding, total bool) map[string]any {
	ts := g.Trophies
	if total {
		ts = g.TotalTrophies
	}
	types := map[int64]int64{}
	for id, n := range ts {
		types[e.Config.Get("Trophy", id).N("type")] += n
	}
	keys := []int64{}
	for k := range types {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	trophies := []map[string]any{}
	for _, k := range keys {
		trophies = append(trophies, map[string]any{"type": k, "count": types[k]})
	}
	return map[string]any{"unionId": g.UnionID, "serverId": g.ServerID, "honor": e.honorStandingScore(g, total), "trophies": trophies, "master": g.Master, "name": g.Name, "flag": g.Flag}
}
func (e *Engine) honorSorted(rows []*HonorStanding, total bool) []*HonorStanding {
	out := []*HonorStanding{}
	minimum := e.Config.Constants.N("UNION_HONOR_RANK_MIN_HONOR")
	for _, g := range rows {
		if e.honorStandingScore(g, total) >= minimum {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := e.honorStandingScore(out[i], total), e.honorStandingScore(out[j], total)
		if a == b {
			return out[i].UnionID < out[j].UnionID
		}
		return a > b
	})
	return out
}

// RecordUnionHonor is called by a real gameplay result in that result's storage
// transaction. eventKey is a durable result identity, never a connection seq.
// The caller supplies all current guild members; missing participants retry.
func (e *Engine) RecordUnionHonor(shared *storage.Role, roles map[string]*storage.Role, eventKey string, unionID, honor, trophyTid int64) error {
	if eventKey == "" || len(eventKey) > 200 || honor < 0 || honor > 1000000 || (honor == 0 && trophyTid == 0) {
		return Deny("invalid union honor result")
	}
	if trophyTid != 0 && e.Config.Get("Trophy", trophyTid) == nil {
		return Deny("unknown trophy result")
	}
	weight := int64(0)
	if trophyTid != 0 {
		weight = e.Config.Get("TrophyType", e.Config.Get("Trophy", trophyTid).N("type")).N("score")
		if weight <= 0 {
			return Deny("invalid trophy weight")
		}
	}
	if weight > 9007199254740991-honor {
		return Deny("union honor overflow")
	}
	delta := honor + weight
	h, err := e.honorLedger(shared)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("%d:%s", unionID, eventKey)
	identity := fmt.Sprintf("%d/%d", honor, trophyTid)
	if old, ok := h.Events[key]; ok {
		if old != identity {
			return Deny("union result identity reused with different award")
		}
		return nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	guild := u.Guilds[unionID]
	if guild == nil || len(guild.Members) == 0 {
		return Deny("union result has no members")
	}
	for id, m := range guild.Members {
		r := roles[m.Account]
		if r == nil || r.ID != id {
			return ErrUnionParticipants
		}
		score, err := e.UnionHonorScore(r)
		if err != nil {
			return err
		}
		if score > 9007199254740991-delta || (trophyTid != 0 && Get(r, Key(40051, trophyTid)) >= 9007199254740991) {
			return Deny("union honor overflow")
		}
	}
	g := h.Guilds[unionID]
	if g == nil {
		g = &HonorStanding{UnionID: unionID, Trophies: map[int64]int64{}, TotalTrophies: map[int64]int64{}, Members: map[int64]UnionMember{}}
		h.Guilds[unionID] = g
	}
	if e.honorStandingScore(g, true) > 9007199254740991-delta || e.honorStandingScore(g, false) > 9007199254740991-delta {
		return Deny("union honor overflow")
	}
	g.Master, g.Name, g.Flag = guild.Leader, guild.Name, guild.Flag
	g.Honor += honor
	g.TotalHonor += honor
	if trophyTid != 0 {
		g.Trophies[trophyTid]++
		g.TotalTrophies[trophyTid]++
	}
	for id, m := range guild.Members {
		r := roles[m.Account]
		g.Members[id] = m
		g.ServerID = Get(r, 1061)
		r.Set(41051, Get(r, 41051)+honor)
		if trophyTid != 0 {
			r.Set(Key(40051, trophyTid), Get(r, Key(40051, trophyTid))+1)
		}
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return err
	}
	meta := unionMetadataFor(metadata, unionID)
	if meta.Month != h.Month {
		meta.Month = h.Month
		meta.MonthHonor = 0
	}
	if meta.MonthHonor < 0 || meta.MonthHonor > 9007199254740991-honor {
		return Deny("monthly honor overflow")
	}
	meta.MonthHonor += honor
	if trophyTid != 0 {
		meta.Trophies = append(meta.Trophies, UnionTrophy{TrophyTid: trophyTid, At: e.Sec() * 1000})
	}
	if err = writePrivate(shared, UnionMetadataKey, metadata); err != nil {
		return err
	}
	h.Events[key] = identity
	e.honorOpenCelebration(h, g, guild)
	return writePrivate(shared, unionHonorLedgerKey, h)
}
func honorReward(rank int, master bool) int64 {
	if rank < 1 || rank > 100 {
		return 0
	}
	n := int64(20)
	if rank == 1 {
		n = 100
	} else if rank <= 3 {
		n = 50
	}
	if master {
		return n / 2
	}
	return n
}
func honorAward(n int64) *Award { return &Award{IDs: []int64{Key(13005, 101000)}, Counts: []int64{n}} }
func (e *Engine) honorRank(h *HonorLedger, u *UnionRegistry, actor *storage.Role, op string) (any, error) {
	total, last := op == "getTotalRank", op == "getLastMonthRank"
	rows := []*HonorStanding{}
	for _, g := range h.Guilds {
		rows = append(rows, g)
	}
	if last {
		rows = []*HonorStanding{}
		if h.Previous != nil && h.Previous.Month == honorPreviousMonth(e.Sec()) {
			rows = h.Previous.Rows
		}
	}
	sorted := e.honorSorted(rows, total)
	mine := int64(0)
	if g := u.ForRole(actor.ID); g != nil {
		mine = g.ID
	}
	if last {
		mine = 0
		for _, g := range sorted {
			if m, ok := g.Members[actor.ID]; ok && m.Account == actor.Account {
				mine = g.UnionID
				break
			}
		}
	}
	var self any
	myRank := 0
	rank := []map[string]any{}
	for i, g := range sorted {
		if i < 100 {
			rank = append(rank, e.honorWire(g, total))
		}
		if g.UnionID == mine {
			myRank = i + 1
			self = e.honorWire(g, total)
		}
	}
	claim := 0
	if last && myRank > 0 && myRank <= 100 && e.honorClaimOpen() {
		claim = 1
		if h.Previous.Claims[actor.ID] {
			claim = 2
		}
	}
	return map[string]any{"rank": rank, "self": self, "myRank": myRank, "claim": claim}, nil
}
func (e *Engine) honorClaimOpen() bool {
	t := time.Unix(e.Sec(), 0).UTC().Add(8 * time.Hour)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).Unix() - 28800
	return e.Sec() < start+e.Config.Constants.N("UNION_HONOR_LAST_SHOW_DURATION")
}
func (e *Engine) honorRankRewards() any {
	tiers := [][2]int{{1, 1}, {2, 3}, {4, 100}}
	rewards, masters := []any{}, []any{}
	for _, r := range tiers {
		rewards = append(rewards, map[string]any{"startRank": r[0], "endRank": r[1], "awardData": honorAward(honorReward(r[0], false))})
		masters = append(masters, map[string]any{"startRank": r[0], "endRank": r[1], "awardData": honorAward(honorReward(r[0], true))})
	}
	return map[string]any{"rewardList": rewards, "masterRewardList": masters}
}

func (e *Engine) UnionHonorAction(shared, actor *storage.Role, op string, kind, tid, unionID, id, index int64, filter map[int64][]int64) (any, error) {
	if op == "claim" {
		return e.UnionHonorClaim(shared, actor, kind, tid)
	}
	if Get(actor, Key(2004, 6111)) == 0 {
		return nil, Deny("union honor locked")
	}
	h, err := e.honorLedger(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	today := (e.Sec() + 28800) / 86400
	kissDay, err := readPrivate[int64](actor, "union:honor:kiss-day")
	if err != nil {
		return nil, err
	}
	if kissDay != today {
		actor.Set(42051, 0)
	}
	var data any
	switch op {
	case "getCurrentMonthRank", "getLastMonthRank", "getTotalRank":
		data, err = e.honorRank(h, u, actor, op)
	case "getCurrentMonthRankRewards", "getLastMonthRankRewards":
		data = e.honorRankRewards()
	case "getGroupUnions":
		unions := []any{}
		members := []any{}
		mine := int64(0)
		if g := u.ForRole(actor.ID); g != nil {
			mine = g.ID
			for _, m := range g.Members {
				members = append(members, map[string]any{"memberId": m.ID, "pos": m.Job})
			}
		}
		ids := []int64{}
		for id := range u.Guilds {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			g := u.Guilds[id]
			if len(g.Members) == 0 {
				continue
			}
			honor := int64(0)
			server := Get(actor, 1061)
			if s := h.Guilds[id]; s != nil {
				honor = e.honorStandingScore(s, false)
				server = s.ServerID
			}
			unions = append(unions, map[string]any{"unionId": id, "name": g.Name, "serverId": server, "honor": honor})
		}
		data = map[string]any{"unions": unions, "members": members, "myUnion": mine}
	case "kiss":
		guild := u.ForRole(actor.ID)
		if guild == nil || guild.Members[actor.ID].Account != actor.Account {
			return nil, Deny("honor kiss requires union membership")
		}
		if kissDay == today {
			return nil, Deny("already kissed honor rank today")
		}
		rank, x := e.honorRank(h, u, actor, "getCurrentMonthRank")
		if x != nil {
			return nil, x
		}
		if len(rank.(map[string]any)["rank"].([]map[string]any)) == 0 {
			return nil, Deny("honor rank has no entries")
		}
		award := NewAward()
		ids, counts := e.Config.Constants.A("UNION_HONOR_KISS_REWARD"), e.Config.Constants.A("UNION_HONOR_KISS_REWARD_NUM")
		if len(ids) == 0 || len(ids) != len(counts) {
			return nil, Deny("kiss reward unavailable")
		}
		for i, item := range ids {
			if err = e.Grant(actor, award, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
				return nil, err
			}
		}
		actor.Set(42051, 1)
		if err = writePrivate(actor, "union:honor:kiss-day", today); err != nil {
			return nil, err
		}
		data = award
	case "claimLastMonthRank":
		if !e.honorClaimOpen() || h.Previous == nil || h.Previous.Month != honorPreviousMonth(e.Sec()) || h.Previous.Claims[actor.ID] {
			return nil, Deny("monthly honor award unavailable")
		}
		rows := e.honorSorted(h.Previous.Rows, false)
		var award *Award
		for i, g := range rows {
			member, ok := g.Members[actor.ID]
			if !ok || member.Account != actor.Account || i >= 100 {
				continue
			}
			n := honorReward(i+1, false)
			if g.Master == actor.ID {
				n += honorReward(i+1, true)
			}
			award = NewAward()
			if err = e.Grant(actor, award, 101000, n); err != nil {
				return nil, err
			}
			if h.Previous.Claims == nil {
				h.Previous.Claims = map[int64]bool{}
			}
			h.Previous.Claims[actor.ID] = true
			break
		}
		if award == nil {
			return nil, Deny("no frozen monthly award eligibility")
		}
		data = award
	default:
		data, err = e.honorCelebration(h, u, actor, op, unionID, tid, id, index, filter)
	}
	if err != nil {
		return nil, err
	}
	if err = writePrivate(shared, unionHonorLedgerKey, h); err != nil {
		return nil, err
	}
	return data, nil
}
