package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const LoveForeverActivityID int64 = 855

func (e *Engine) LoveForeverProject(r *storage.Role) error {
	old, err := readPrivate[int64](r, "love-forever-project-period")
	if err != nil {
		return err
	}
	period, _, _ := e.activityPeriod()
	if old != period {
		for _, id := range []int64{1182, 2182, 3182, 4182, 13182} {
			r.Set(id, 0)
		}
		r.Set(5182, false)
		r.Set(11182, false)
		return writePrivate(r, "love-forever-project-period", period)
	}
	return nil
}

// Only the original joinBatchMark dirty attribute is writable; scores and
// claims are always derived from the committed activity ledger.
func (e *Engine) LoveForeverUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 855); err != nil {
		return err
	}
	if id != 5182 || value < 0 || value > 1 || value == 1 && Get(r, 3182) < 3 {
		return Deny("batch attendance preference locked")
	}
	r.Set(id, value != 0)
	return nil
}

type LoveForeverNotice struct {
	Account string
	Opcode  int
	Data    any
}

func (e *Engine) LoveForeverEventState(w *storage.Role) (map[int64]int64, error) {
	s, err := e.loveWorld(w)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	for id, sh := range s.Shows {
		out[id] = int64(len(sh.Joined))
	}
	return out, nil
}
func (e *Engine) LoveForeverNotices(w *storage.Role, before map[int64]int64) ([]LoveForeverNotice, error) {
	s, err := e.loveWorld(w)
	if err != nil {
		return nil, err
	}
	out := []LoveForeverNotice{}
	ids := []int64{}
	for id := range s.Shows {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		sh := s.Shows[id]
		old, exists := before[id]
		if sh.Over <= e.Sec()*1000 || exists && old == int64(len(sh.Joined)) {
			continue
		}
		for _, m := range s.Members {
			if !exists {
				out = append(out, LoveForeverNotice{m.Account, 51730010, loveShowView(sh, m.ID)})
			} else {
				snap := e.loveSnapshot(s, m)
				snap["updateShow"] = map[string]any{"showId": id, "attendCount": len(sh.Joined)}
				out = append(out, LoveForeverNotice{m.Account, 51730003, snap})
			}
		}
	}
	return out, nil
}

type loveGift struct {
	SenderID   int64  `json:"senderId"`
	ReceiverID int64  `json:"receiverId"`
	GiftID     int64  `json:"giftId"`
	GiftNum    int64  `json:"giftNum"`
	Time       int64  `json:"time"`
	Blessing   string `json:"blessing"`
}
type loveMember struct {
	Sent                                                            map[int64]map[int64]int64
	Account                                                         string
	ID, Server, Union, Score, Day, AttendToday, Attend, RewardCount int64
	Like                                                            bool
	Counts, Scores                                                  map[int64]int64
	Bag                                                             []loveGift
}
type loveShow struct {
	ID, Sender, Receiver, Over int64
	Joined                     map[int64]bool
	Claimed                    map[int64]map[int64]bool
	Settled                    map[int64]bool
}
type loveWorld struct {
	Period, Serial int64
	Members        map[int64]*loveMember
	Shows          map[int64]*loveShow
	Barrage        []loveGift
}

func LoveForeverWorldAccount(server int64) string {
	return fmt.Sprintf("\x00system/love-forever/%d", server)
}
func LoveForeverWorldInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000855, Account: account, Attributes: map[string]any{}}
}
func (e *Engine) loveWorld(w *storage.Role) (*loveWorld, error) {
	s, err := readPrivate[*loveWorld](w, "love-forever:v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	if s == nil || s.Period != p {
		s = &loveWorld{Period: p, Members: map[int64]*loveMember{}, Shows: map[int64]*loveShow{}, Barrage: []loveGift{}}
	}
	return s, nil
}
func (e *Engine) loveDay(m *loveMember) {
	d := (e.Sec() + 28800) / 86400
	if m.Day != d {
		m.Day = d
		m.AttendToday = 0
		m.Counts = map[int64]int64{}
		m.Scores = map[int64]int64{}
	}
}
func (e *Engine) LoveForeverPeer(w *storage.Role, id int64) (string, error) {
	s, err := e.loveWorld(w)
	if err != nil {
		return "", err
	}
	if m := s.Members[id]; m != nil {
		return m.Account, nil
	}
	return "", nil
}
func loveView(m, viewer *loveMember) any {
	send, recv := map[int64]int64{}, map[int64]int64{}
	for id, n := range viewer.Sent[m.ID] {
		send[id] = n
	}
	for id, n := range m.Sent[viewer.ID] {
		recv[id] = n
	}
	return map[string]any{"playerId": m.ID, "sendRecord": send, "receiveRecord": recv}
}

func loveShowView(s *loveShow, id int64) map[string]any {
	// The native observation scene unconditionally filters ridList to populate
	// its audience seats and reserves one separate setMine seat for the viewer.
	// Keep an empty array on the wire even when no other attendee exists.
	rids := []int64{}
	for rid, joined := range s.Joined {
		if joined && rid != id {
			rids = append(rids, rid)
		}
	}
	sort.Slice(rids, func(i, j int) bool { return rids[i] < rids[j] })
	got := func(pid int64) []int64 {
		a := []int64{}
		for lv := int64(0); lv < 3; lv++ {
			if s.Claimed[pid][lv] {
				a = append(a, lv)
			}
		}
		return a
	}
	return map[string]any{"showId": s.ID, "sender": s.Sender, "receiver": s.Receiver, "overTime": s.Over, "attendCount": len(s.Joined), "ridList": rids, "meJoin": s.Joined[id], "sendPlayerGetRewardLv": got(s.Sender), "receivePlayerGetRewardLv": got(s.Receiver)}
}
func (e *Engine) loveProject(r *storage.Role, m *loveMember) error {
	e.loveDay(m)
	period, _, _ := e.activityPeriod()
	if err := writePrivate(r, "love-forever-project-period", period); err != nil {
		return err
	}
	r.Set(1182, m.AttendToday)
	r.Set(2182, e.Sec()*1000)
	r.Set(3182, m.Attend)
	r.Set(4182, 855)
	r.Set(11182, m.Like)
	r.Set(13182, m.RewardCount)
	p, err := e.activityProgress(r, 855)
	if err != nil {
		return err
	}
	p.Joined = true
	p.Score = m.Score
	return saveActivityProgress(r, 855, p)
}
func (e *Engine) LoveForeverSnapshot(w *storage.Role, id int64) (any, error) {
	s, err := e.loveWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[id]
	if m == nil {
		return nil, nil
	}
	return e.loveSnapshot(s, m), nil
}
func (e *Engine) loveSnapshot(s *loveWorld, m *loveMember) map[string]any {
	id := m.ID
	e.loveDay(m)
	settle := false
	for _, sh := range s.Shows {
		if (sh.Sender == id || sh.Receiver == id) && sh.Over <= e.Sec()*1000 && !sh.Settled[id] {
			settle = true
		}
	}
	return map[string]any{"giftIsEmpty": len(m.Bag) == 0, "canSettleShow": settle, "like": m.Like, "showRewardCount": m.RewardCount, "todayDate": e.Sec() * 1000, "todayLimitRecord": map[string]any{"giftCountMap": m.Counts, "giftScoreMap": m.Scores}}
}
func loveForeverDefinition() ActivityDefinition {
	return activityDefinitionByID(855)
}
func decorateLoveForever(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, p := range [][2]string{{"QIXI_SCORE_ID", "157000"}, {"QIXI_GIFT_ITEM", "157001|157002|157003"}, {"QIXI_GIFT_SCORE", "10|30|100"}, {"QIXI_GIFT_REWARD_ITEM", "157004|157005|157006"}, {"QIXI_RECEIVE_REWARD_LIMIT", "100|30|10"}, {"QIXI_RECEIVE_SCORE_LIMIT", "1000|900|1000"}, {"QIXI_COBC_DURATION", "300"}, {"QIXI_COBC_WATCH_REWARD", "101000=1|1"}, {"QIXI_WORSHIP_REWARD", "101000=5"}, {"QIXI_COBC_WATCH_LIMIT", "10"}, {"QIXI_COBC_ONECLICK_UNLOCK", "3"}, {"QIXI_COBC_LEVEL_EXP", "0;2;5"}, {"QIXI_COBC_LEVEL_REWARD", "101000=1;101000=2;101000=3"}, {"QIXI_COBC_LEVEL_SCORE_REWARD", "1;2;3"}, {"QIXI_SHOW_BATCH_UNLOCK", "3"}, {"IS_OPEN_PLOY", "0"}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	cc["paramConfig"] = params
	for _, v := range cc["mallConfig"].([]any) {
		v.(map[string]any)["mallTempMsg"].(map[string]any)["shopType"] = 272
	}
}

// Caller holds one Store.TransactionMany over the world, actor and gift recipient.
// World mutations are rolled back with inventory and receipt mutations on refusal.
func (e *Engine) LoveForever(w, r, peer *storage.Role, op string, a gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 855); err != nil {
		return nil, err
	}
	s, err := e.loveWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[r.ID]
	if m == nil {
		if op != "syncData" && op != "enter" {
			return nil, Deny("enter activity first")
		}
		if len(s.Members) >= 1000 {
			return nil, Deny("participant capacity reached")
		}
		m = &loveMember{Account: r.Account, ID: r.ID, Server: Get(r, 1061), Bag: []loveGift{}}
		s.Members[r.ID] = m
	}
	if m.Account != r.Account || m.Server != Get(r, 1061) {
		return nil, Deny("activity identity changed")
	}
	m.Union = Get(r, 1052)
	e.loveDay(m)
	if (op == "sendGift" || op == "joinShow") && !e.activityOpen() {
		return nil, Deny("activity settled")
	}
	var out any = map[string]any{}
	award := NewAward()
	grant := func(id, n int64) error { return e.Grant(r, award, id, n) }
	claim := func(sh *loveShow, lv int64) error {
		if sh.Sender != r.ID && sh.Receiver != r.ID {
			return Deny("not a meeting owner")
		}
		if lv < 0 || lv > 2 || int64(len(sh.Joined)) < []int64{0, 2, 5}[lv] {
			return Deny("meeting level unavailable")
		}
		if sh.Claimed[r.ID] == nil {
			sh.Claimed[r.ID] = map[int64]bool{}
		}
		if sh.Claimed[r.ID][lv] {
			return Deny("meeting reward already claimed")
		}
		if err := grant(101000, lv+1); err != nil {
			return err
		}
		if err := grant(157000, lv+1); err != nil {
			return err
		}
		m.Score += lv + 1
		m.RewardCount++
		sh.Claimed[r.ID][lv] = true
		return nil
	}
	switch op {
	case "syncData":
	case "enter":
		members := []*loveMember{}
		for _, v := range s.Members {
			members = append(members, v)
		}
		sort.Slice(members, func(i, j int) bool {
			if members[i].Score == members[j].Score {
				return members[i].ID < members[j].ID
			}
			return members[i].Score > members[j].Score
		})
		top := []any{}
		rank := 0
		for i, v := range members {
			if v.Score <= 0 {
				continue
			}
			if v.ID == r.ID {
				rank = i + 1
			}
			if len(top) < 3 {
				top = append(top, map[string]any{"playerId": v.ID, "score": v.Score, "broId": 0, "broScore": 0})
			}
		}
		out = map[string]any{"rankList": top, "myRank": rank, "myScore": m.Score}
	case "getFriendList", "getFriendById":
		list := []any{}
		ids := []int64{}
		for id := range s.Members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			v := s.Members[id]
			if id == r.ID || v.Server != m.Server {
				continue
			}
			if op == "getFriendById" && id != a.N("targetId") {
				continue
			}
			if a["isUnion"] == true && (m.Union == 0 || v.Union != m.Union) {
				continue
			}
			e.loveDay(v)
			list = append(list, loveView(v, m))
			if len(list) >= 100 {
				break
			}
		}
		if op == "getFriendById" {
			if len(list) == 0 {
				return nil, Deny("player unavailable")
			}
			out = list[0]
		} else {
			out = map[string]any{"donateList": list}
		}
	case "sendGift":
		id, n := a.N("giftId"), a.N("giftNum")
		idx := id - 157001
		target := s.Members[a.N("targetPlayerId")]
		if idx < 0 || idx > 2 || n < 1 || n > 100 || (idx == 2 && n > 10) {
			return nil, Deny("invalid gift quantity")
		}
		if target == nil || target.ID == r.ID || target.Server != m.Server || peer == nil || peer.ID != target.ID || peer.Account != target.Account || Get(peer, 1061) != m.Server || Get(peer, Key(2004, 8002)) == 0 {
			return nil, Deny("recipient unavailable")
		}
		e.loveDay(target)
		limit := []int64{100, 30, 10}[idx]
		if n > limit-target.Counts[id] {
			n = limit - target.Counts[id]
		}
		if n <= 0 {
			return nil, Deny("recipient daily limit reached")
		}
		if len(target.Bag) >= 500 {
			return nil, Deny("recipient gift bag full")
		}
		active := int64(0)
		for _, sh := range s.Shows {
			if sh.Over > e.Sec()*1000 {
				active++
			}
		}
		if idx == 2 && active+n > 20 {
			return nil, Deny("active meeting capacity reached")
		}
		if idx == 2 && len(s.Shows)+int(n) > 500 {
			return nil, Deny("meeting capacity reached")
		}
		if err := Spend(r, id, n); err != nil {
			return nil, err
		}
		if err := grant(id+3, n); err != nil {
			return nil, err
		}
		score := []int64{10, 30, 100}[idx] * n
		if err := e.Grant(peer, NewAward(), 157000, score); err != nil {
			return nil, err
		}
		target.Score += score
		target.Counts[id] += n
		if m.Sent == nil {
			m.Sent = map[int64]map[int64]int64{}
		}
		if m.Sent[target.ID] == nil {
			m.Sent[target.ID] = map[int64]int64{}
		}
		m.Sent[target.ID][id] += n
		target.Scores[id] += score
		blessing, _ := a["blessing"].(string)
		g := loveGift{r.ID, target.ID, id, n, e.Sec() * 1000, blessing}
		target.Bag = append(target.Bag, g)
		s.Barrage = append(s.Barrage, g)
		if len(s.Barrage) > 100 {
			s.Barrage = s.Barrage[len(s.Barrage)-100:]
		}
		if idx == 2 {
			for i := int64(0); i < n; i++ {
				s.Serial++
				sid := s.Period*1000 + s.Serial
				s.Shows[sid] = &loveShow{ID: sid, Sender: r.ID, Receiver: target.ID, Over: e.Sec()*1000 + 300000, Joined: map[int64]bool{}, Claimed: map[int64]map[int64]bool{}, Settled: map[int64]bool{}}
			}
		}
		if err := e.loveProject(peer, target); err != nil {
			return nil, err
		}
		out = map[string]any{"costNum": n, "awardData": award}
		if err := e.journeyTaskEvent(r, 855, 1, n); err != nil {
			return nil, err
		}
	case "lookGiftBag":
		list := []any{}
		for _, g := range m.Bag {
			list = append(list, map[string]any{"playerId": g.SenderID, "itemId": g.GiftID + 3, "itemNum": g.GiftNum, "time": g.Time, "blessing": g.Blessing})
		}
		out = list
	case "getGiftBag":
		if len(m.Bag) == 0 {
			return nil, Deny("gift bag empty")
		}
		for _, g := range m.Bag {
			if err := grant(g.GiftID+3, g.GiftNum); err != nil {
				return nil, err
			}
		}
		m.Bag = []loveGift{}
		out = award
	case "getBarrage":
		out = map[string]any{"list": s.Barrage}
	case "getShowList":
		list := []any{}
		ids := []int64{}
		for id := range s.Shows {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if sh := s.Shows[id]; sh.Over > e.Sec()*1000 {
				list = append(list, loveShowView(sh, r.ID))
			}
		}
		out = map[string]any{"meetingList": list}
	case "getShowDetail":
		sh := s.Shows[a.N("showId")]
		if sh == nil || sh.Over <= e.Sec()*1000 {
			return nil, Deny("meeting expired")
		}
		out = loveShowView(sh, r.ID)
	case "joinShow":
		target := s.Shows[a.N("showId")]
		if target == nil || target.Over <= e.Sec()*1000 {
			return nil, Deny("meeting expired")
		}
		batch, _ := a["attendAll"].(bool)
		if batch && m.Attend < 3 {
			return nil, Deny("batch attendance locked")
		}
		count := int64(0)
		ids := []int64{target.ID}
		if batch {
			ids = []int64{}
			for id := range s.Shows {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		}
		for _, id := range ids {
			sh := s.Shows[id]
			if sh.Over <= e.Sec()*1000 || sh.Joined[r.ID] {
				continue
			}
			if len(sh.Joined) >= 10000 {
				return nil, Deny("meeting visitor capacity reached")
			}
			sh.Joined[r.ID] = true
			m.Attend++
			count++
			if m.AttendToday < 10 {
				if err := grant(101000, 1); err != nil {
					return nil, err
				}
			}
			m.AttendToday++
		}
		if count == 0 {
			return nil, Deny("already attended")
		}
		if err := e.journeyTaskEvent(r, 855, 2, count); err != nil {
			return nil, err
		}
		out = map[string]any{"attendCount": len(target.Joined), "successJoinMeetingCount": count, "awardData": award}
	case "getMeetingReward":
		sh := s.Shows[a.N("showId")]
		if sh == nil || sh.Over <= e.Sec()*1000 {
			return nil, Deny("meeting expired")
		}
		if err := claim(sh, a.N("idx")); err != nil {
			return nil, err
		}
		out = award
	case "getMeetingRewardBatch", "getSettleShowReward":
		ended := op == "getSettleShowReward"
		if !ended && m.RewardCount < 3 {
			return nil, Deny("batch reward locked")
		}
		list := []any{}
		count := int64(0)
		ids := []int64{}
		for id := range s.Shows {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			sh := s.Shows[id]
			if (sh.Sender != r.ID && sh.Receiver != r.ID) || (sh.Over <= e.Sec()*1000) != ended || sh.Settled[r.ID] {
				continue
			}
			before := len(award.IDs)
			for lv := int64(0); lv < 3; lv++ {
				if int64(len(sh.Joined)) >= []int64{0, 2, 5}[lv] && !sh.Claimed[r.ID][lv] {
					if err := claim(sh, lv); err != nil {
						return nil, err
					}
					count++
				}
			}
			if ended {
				sh.Settled[r.ID] = true
				list = append(list, map[string]any{"meeting": loveShowView(sh, r.ID), "awardData": &Award{IDs: append([]int64{}, award.IDs[before:]...), Counts: append([]int64{}, award.Counts[before:]...)}})
			}
		}
		if ended {
			out = map[string]any{"list": list}
		} else {
			if count == 0 {
				return nil, Deny("no meeting reward")
			}
			out = map[string]any{"award": award, "count": count}
		}
	case "like":
		if e.activityOpen() {
			return nil, Deny("settlement not open")
		}
		if m.Like {
			return nil, Deny("already liked")
		}
		if err := grant(101000, 5); err != nil {
			return nil, err
		}
		m.Like = true
		out = award
	default:
		return nil, Deny("unknown love-forever operation")
	}
	if err := e.loveProject(r, m); err != nil {
		return nil, err
	}
	if err := writePrivate(w, "love-forever:v1", s); err != nil {
		return nil, err
	}
	return out, nil
}
