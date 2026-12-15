package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode/utf8"
)

type RocketMakeInput struct {
	Count, ItemID, LaunchID, SeatIndex, GiantID, SpacesuitID, Page, PlayerID int64
	Message, Name                                                            string
	Qualities                                                                []int64
	EmptyOnly                                                                bool
}
type rocketMakeSetting struct {
	Message   string  `json:"message" msgpack:"message"`
	Qualities []int64 `json:"suitQualityList" msgpack:"suitQualityList"`
}
type rocketMakeRef struct {
	End    int64
	Giants []int64
}
type rocketMakeState struct {
	Period, Count, Score, LaunchCount int64
	Setting                           rocketMakeSetting
	Refs                              map[int64]rocketMakeRef
	Records                           []map[string]any
}
type rocketMakeSeat struct {
	SeatIndex   int64 `json:"seatIndex" msgpack:"seatIndex"`
	PlayerID    int64 `json:"playerId" msgpack:"playerId"`
	NPC         bool  `json:"npc" msgpack:"npc"`
	GiantID     int64 `json:"giantId" msgpack:"giantId"`
	SpacesuitID int64 `json:"spacesuitId" msgpack:"spacesuitId"`
}
type rocketMakeLaunch struct {
	NoticeScope                                                           string
	RecoveryEnabled, TookOff, Completed, Recovered                        bool
	ID, Period, Rocket, Item, Owner, Server, Site, Prepare, Priority, End int64
	Message                                                               string
	Qualities                                                             []int64
	Seats                                                                 []rocketMakeSeat
	Claimed                                                               map[int64]bool
}
type rocketMakeMember struct {
	Account, Name              string
	Period, Score, LaunchCount int64
}
type rocketMakeWorld struct {
	Next     int64
	Launches map[int64]*rocketMakeLaunch
	Members  map[int64]rocketMakeMember
}

func rocketWorld(r *storage.Role) (rocketMakeWorld, error) {
	w, err := readPrivate[rocketMakeWorld](r, "rocket-make:world:v1")
	if w.Launches == nil {
		w.Launches = map[int64]*rocketMakeLaunch{}
	}
	if w.Members == nil {
		w.Members = map[int64]rocketMakeMember{}
	}
	return w, err
}
func rocketMakePrune(w *rocketMakeWorld, period, now int64) {
	for id, x := range w.Launches {
		if x.Period >= period || now < x.End || !x.Claimed[x.Owner] || x.RecoveryEnabled && !x.Completed {
			continue
		}
		done := true
		for _, z := range x.Seats {
			if z.PlayerID > 0 && !x.Claimed[z.PlayerID] {
				done = false
			}
		}
		if done {
			delete(w.Launches, id)
		}
	}
	retained := map[int64]bool{}
	for _, x := range w.Launches {
		retained[x.Owner] = true
		for _, z := range x.Seats {
			if z.PlayerID > 0 {
				retained[z.PlayerID] = true
			}
		}
	}
	for id, m := range w.Members {
		if m.Period < period && !retained[id] {
			delete(w.Members, id)
		}
	}
}
func RocketMakeAccounts(r *storage.Role) ([]string, error) {
	w, err := rocketWorld(r)
	a := []string{}
	for _, m := range w.Members {
		a = append(a, m.Account)
	}
	sort.Strings(a)
	return a, err
}
func (e *Engine) rocketMakeState(r *storage.Role) (rocketMakeState, error) {
	s, err := readPrivate[rocketMakeState](r, "rocket-make:v1")
	p, _, _, _ := e.RocketWindow()
	if s.Period != p {
		s.Period = p
		s.Count = 0
		s.Score = 0
		s.LaunchCount = 0
	}
	if s.Refs == nil {
		s.Refs = map[int64]rocketMakeRef{}
	}
	if s.Records == nil {
		s.Records = []map[string]any{}
	}
	if s.Setting.Qualities == nil {
		s.Setting.Qualities = []int64{4, 5, 6}
	}
	return s, err
}
func (e *Engine) saveRocketMake(r *storage.Role, s rocketMakeState) error {
	previous, err := readPrivate[rocketMakeState](r, "rocket-make:v1")
	if err != nil {
		return err
	}
	if previous.Period != s.Period {
		r.Set(3335, 0)
	}
	if err := writePrivate(r, "rocket-make:v1", s); err != nil {
		return err
	}
	r.Set(1335, RocketActivityID)
	r.Set(2335, s.Count)
	r.Set(12335, s.LaunchCount)
	pending := int64(0)
	for _, ref := range s.Refs {
		if ref.End <= e.Sec() {
			pending++
		}
	}
	r.Set(9335, pending)
	r.Set(10335, 0)
	p, err := e.activityProgress(r, RocketActivityID)
	if err != nil {
		return err
	}
	p.Progress[1] = s.Count
	return saveActivityProgress(r, RocketActivityID, p)
}
func (e *Engine) RocketMakeProject(r *storage.Role) error {
	if Get(r, Key(2004, 8034)) == 0 {
		return nil
	}
	old, err := readPrivate[rocketMakeState](r, "rocket-make:v1")
	if err != nil {
		return err
	}
	start, _, _, _ := e.RocketWindow()
	if old.Period != start {
		r.Set(3335, 0)
	}
	s, err := e.rocketMakeState(r)
	if err != nil {
		return err
	}
	return e.saveRocketMake(r, s)
}
func (e *Engine) RocketMakeRefresh(world, r *storage.Role) error {
	w, err := rocketWorld(world)
	if err != nil {
		return err
	}
	s, err := e.rocketMakeState(r)
	if err != nil {
		return err
	}
	s.Refs = map[int64]rocketMakeRef{}
	for id, x := range w.Launches {
		if x.Claimed[r.ID] {
			continue
		}
		g := []int64{}
		in := x.Owner == r.ID
		for _, v := range x.Seats {
			if v.PlayerID == r.ID {
				in = true
				g = append(g, v.GiantID)
			}
		}
		if in {
			s.Refs[id] = rocketMakeRef{x.End, g}
		}
	}
	return e.saveRocketMake(r, s)
}
func rocketMakeContains(a []int64, n int64) bool {
	if len(a) == 0 {
		return true
	}
	for _, x := range a {
		if x == n {
			return true
		}
	}
	return false
}
func rocketMakeGiantIDs(s rocketMakeState) []int64 {
	ids := []int64{}
	for _, v := range s.Refs {
		ids = append(ids, v.Giants...)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
func rocketMakeRank(w rocketMakeWorld, id, period int64) int64 {
	m, ok := w.Members[id]
	if !ok || m.Period != period || m.Score == 0 {
		return 0
	}
	rank := int64(1)
	for k, v := range w.Members {
		if v.Period == period && (v.Score > m.Score || v.Score == m.Score && k < id) {
			rank++
		}
	}
	return rank
}
func (e *Engine) rocketMakeWire(w rocketMakeWorld, x *rocketMakeLaunch, rid int64) map[string]any {
	count := int64(0)
	self := false
	for _, s := range x.Seats {
		if s.PlayerID > 0 || s.NPC {
			count++
		}
		if s.PlayerID == rid {
			self = true
		}
	}
	status := int64(1)
	if e.Sec() >= x.Prepare {
		status = 2
	}
	if e.Sec() >= x.End {
		status = 3
	}
	m := w.Members[x.Owner]
	return map[string]any{"launchId": x.ID, "itemId": x.Item, "rocketId": x.Rocket, "siteId": x.Site, "ownerPlayerId": x.Owner, "ownerServerId": x.Server, "ownerName": m.Name, "prepareEndTime": x.Prepare * 1000, "priorityBoardEndTime": x.Priority * 1000, "liftOffEndTime": x.End * 1000, "status": status, "berthCount": len(x.Seats), "occupiedCount": count, "selfBoarded": self, "suitQualityList": x.Qualities, "message": x.Message, "seats": x.Seats, "ownerRank": rocketMakeRank(w, x.Owner, x.Period), "ownerScore": m.Score, "ownerRankGroup": 1, "ownerLaunchCount": m.LaunchCount}
}
func rocketVenue(w rocketMakeWorld, rid, now int64) int64 {
	n := int64(0)
	for _, x := range w.Launches {
		if x.Owner == rid && x.End > now {
			n++
		}
	}
	return n
}

// The native result/record list treats every seat as a participant; an empty
// seat is rendered as a default NPC. Keep full capacity only in hall/detail.
// Copy the view so reading legacy records does not rewrite persisted history.
func rocketMakeResultView(view map[string]any) (map[string]any, error) {
	encoded, err := json.Marshal(view["seats"])
	if err != nil {
		return nil, err
	}
	var seats []rocketMakeSeat
	if err := json.Unmarshal(encoded, &seats); err != nil {
		return nil, err
	}
	occupied := []rocketMakeSeat{}
	for _, seat := range seats {
		if seat.PlayerID > 0 || seat.NPC {
			occupied = append(occupied, seat)
		}
	}
	out := make(map[string]any, len(view))
	for key, value := range view {
		out[key] = value
	}
	out["seats"] = occupied
	out["memberCount"] = len(occupied)
	return out, nil
}
func (e *Engine) RocketMake(world, r *storage.Role, op string, in RocketMakeInput) (any, error) {
	if Get(r, Key(2004, 8034)) == 0 {
		return nil, Deny("rocket activity locked")
	}
	s, err := e.rocketMakeState(r)
	if err != nil {
		return nil, err
	}
	w, err := rocketWorld(world)
	if err != nil {
		return nil, err
	}
	rocketMakePrune(&w, s.Period, e.Sec())
	if len(w.Members) >= 2048 {
		if _, ok := w.Members[r.ID]; !ok {
			return nil, Deny("rocket participant capacity")
		}
	}
	mut := op == "make" || op == "launch" || op == "board" || op == "setting" || op == "urgent"
	if mut && !e.RocketMaking() {
		return nil, Deny("rocket manufacturing closed")
	}
	aw := NewAward()
	out := map[string]any{}
	honor := int64(0)
	now := e.Sec()
	switch op {
	case "enter":
		out["stage"] = e.RocketStage(1)
		out["setting"] = s.Setting
	case "groupInfo":
		server := Get(r, 3001)
		out["groupType"] = 0
		out["participatingServerList"] = []int64{server}
		out["boardableServerList"] = []int64{server}
	case "make":
		if in.Count < 1 || in.Count > 10 || s.Count+in.Count > 100000 {
			return nil, Deny("invalid manufacture count")
		}
		if err = Spend(r, 181002, in.Count); err != nil {
			return nil, err
		}
		ids := []int64{}
		for i := int64(0); i < in.Count; i++ {
			draw, er := randomBelow(12)
			if er != nil {
				return nil, er
			}
			id := draw + 1
			ids = append(ids, id)
			for _, item := range []int64{181002 + id, 181015 + (id-1)/4} {
				if err = e.Grant(r, aw, item, 1); err != nil {
					return nil, err
				}
			}
		}
		s.Count += in.Count
		honor = in.Count
		out["makeIdList"] = ids
	case "launch":
		id := in.ItemID - 181002
		if id < 1 || id > 12 || rocketVenue(w, r.ID, now) >= 3 || len(w.Launches) >= 10000 {
			return nil, Deny("invalid rocket or occupied launch site")
		}
		row := e.Config.Get("RocketMake", id)
		cap := row.N("carryingCapacity")
		if cap < 1 || cap > 1000 {
			return nil, Deny("invalid rocket capacity")
		}
		if err = Spend(r, in.ItemID, 1); err != nil {
			return nil, err
		}
		w.Next++
		if w.Next > 9007199254740991 {
			return nil, Deny("launch identifier exhausted")
		}
		x := &rocketMakeLaunch{ID: w.Next, Period: s.Period, Rocket: id, Item: in.ItemID, Owner: r.ID, Server: Get(r, 3001), Site: row.N("site"), Prepare: now + 3600, Priority: now + 600, End: now + 3660, Message: s.Setting.Message, Qualities: append([]int64{}, s.Setting.Qualities...), Seats: []rocketMakeSeat{}, Claimed: map[int64]bool{}}
		if x.Site < 1 {
			x.Site = 1
		}
		for i := int64(0); i < cap; i++ {
			x.Seats = append(x.Seats, rocketMakeSeat{SeatIndex: i})
		}
		w.Launches[x.ID] = x
		s.LaunchCount++
		honor = 5
		out["rocket"] = e.rocketMakeWire(w, x, r.ID)
	case "board":
		x := w.Launches[in.LaunchID]
		if x == nil || x.Period != s.Period || now >= x.Prepare || in.SeatIndex < 0 || in.SeatIndex >= int64(len(x.Seats)) {
			return nil, Deny("rocket boarding unavailable")
		}
		seat := &x.Seats[in.SeatIndex]
		if seat.PlayerID > 0 || seat.NPC || in.SpacesuitID < 181015 || in.SpacesuitID > 181017 || Get(r, Key(1022, in.GiantID)) == 0 {
			return nil, Deny("seat, suit or giant unavailable")
		}
		q := e.Config.Get("Item", in.SpacesuitID).N("quality")
		if now < x.Priority && !rocketMakeContains(x.Qualities, q) {
			return nil, Deny("priority suit required")
		}
		for _, v := range w.Launches {
			for _, z := range v.Seats {
				if z.PlayerID == r.ID && !v.Claimed[r.ID] && z.GiantID == in.GiantID {
					return nil, Deny("giant already embarked")
				}
			}
		}
		if err = Spend(r, in.SpacesuitID, 1); err != nil {
			return nil, err
		}
		*seat = rocketMakeSeat{SeatIndex: in.SeatIndex, PlayerID: r.ID, GiantID: in.GiantID, SpacesuitID: in.SpacesuitID}
		full := true
		for _, z := range x.Seats {
			if z.PlayerID == 0 && !z.NPC {
				full = false
			}
		}
		if full && x.Prepare > now+300 {
			x.Prepare = now + 300
			x.End = x.Prepare + 60
		}
		honor = 2
		out["rocket"] = e.rocketMakeWire(w, x, r.ID)
	case "urgent":
		_, end, _, _ := e.RocketWindow()
		x := w.Launches[in.LaunchID]
		if x == nil || x.Owner != r.ID || now >= x.Prepare || now < end-3600 {
			return nil, Deny("urgent boarding not available")
		}
		npc := int64(0)
		for _, row := range e.Config.Tables["RocketNpcGiant"] {
			npc = row.N("tid")
			if npc > 0 {
				break
			}
		}
		if npc == 0 {
			return nil, Deny("missing system passenger configuration")
		}
		for i := range x.Seats {
			if x.Seats[i].PlayerID == 0 && !x.Seats[i].NPC {
				x.Seats[i].NPC = true
				x.Seats[i].GiantID = npc
			}
		}
		if x.Prepare > now+60 {
			x.Prepare = now + 60
			x.End = x.Prepare + 60
		}
		out["rocket"] = e.rocketMakeWire(w, x, r.ID)
	case "setting":
		if utf8.RuneCountInString(in.Message) > 80 || strings.ContainsAny(in.Message, "\x00\r\n") || len(in.Qualities) > 3 {
			return nil, Deny("invalid rocket settings")
		}
		seen := map[int64]bool{}
		for _, q := range in.Qualities {
			if q < 4 || q > 6 || seen[q] {
				return nil, Deny("invalid suit quality")
			}
			seen[q] = true
		}
		s.Setting = rocketMakeSetting{in.Message, append([]int64{}, in.Qualities...)}
		for _, x := range w.Launches {
			if x.Owner == r.ID && now < x.Prepare {
				x.Message = in.Message
				x.Qualities = s.Setting.Qualities
			}
		}
		out["setting"] = s.Setting
	case "rocketInfo":
		x := w.Launches[in.LaunchID]
		if x == nil {
			return nil, Deny("rocket not found")
		}
		out["rocket"] = e.rocketMakeWire(w, x, r.ID)
		out["ownerRank"] = rocketMakeRank(w, x.Owner, x.Period)
		out["ownerScore"] = w.Members[x.Owner].Score
	case "rocketList", "rocketSearch":
		if in.Page < 0 || in.Page > 500 || utf8.RuneCountInString(in.Name) > 80 || in.PlayerID < 0 || len(in.Qualities) > 3 {
			return nil, Deny("invalid rocket query")
		}
		for _, q := range in.Qualities {
			if q < 4 || q > 6 {
				return nil, Deny("invalid quality filter")
			}
		}
		ids := []int64{}
		for id, x := range w.Launches {
			if x.Period != s.Period || now >= x.Prepare {
				continue
			}
			if op == "rocketSearch" && (in.PlayerID > 0 && x.Owner != in.PlayerID || in.Name != "" && !strings.Contains(w.Members[x.Owner].Name, in.Name) && fmt.Sprint(x.Owner) != in.Name) {
				continue
			}
			ok := len(in.Qualities) == 0
			for _, q := range in.Qualities {
				if now >= x.Priority || rocketMakeContains(x.Qualities, q) {
					ok = true
				}
			}
			if !ok {
				continue
			}
			if in.EmptyOnly {
				empty := false
				for _, z := range x.Seats {
					if z.PlayerID == 0 && !z.NPC {
						empty = true
					}
				}
				if !empty {
					continue
				}
			}
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
		page := in.Page
		if page == 0 {
			page = 1
		}
		start := (page - 1) * 20
		list := []any{}
		for j := start; j < int64(len(ids)) && j < start+20; j++ {
			list = append(list, e.rocketMakeWire(w, w.Launches[ids[j]], r.ID))
		}
		out["list"] = list
		out["page"] = page
		out["total"] = len(ids)
		out["hasMore"] = start+20 < int64(len(ids))
	case "recordList":
		list := []map[string]any{}
		for _, record := range s.Records {
			view, er := rocketMakeResultView(record)
			if er != nil {
				return nil, er
			}
			list = append(list, view)
		}
		out["list"] = list
	case "settle":
		list := []any{}
		ids := []int64{}
		for id := range w.Launches {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if len(list) >= 5 {
				break
			}
			x := w.Launches[id]
			if now < x.End || x.Claimed[r.ID] || x.RecoveryEnabled && !x.Completed {
				continue
			}
			role := int64(0)
			own := x.Owner == r.ID
			suits := []int64{}
			for _, z := range x.Seats {
				if z.PlayerID == r.ID {
					suits = append(suits, z.SpacesuitID)
				}
			}
			if own {
				role = 1
			}
			if len(suits) > 0 {
				role += 2
			}
			if role == 0 {
				continue
			}
			my := NewAward()
			if own {
				if err = e.Grant(r, my, 182001+(x.Rocket-1)/4, 1); err != nil {
					return nil, err
				}
			}
			for _, su := range suits {
				if err = e.Grant(r, my, 182001+su-181015, 1); err != nil {
					return nil, err
				}
			}
			x.Claimed[r.ID] = true
			v := e.rocketMakeWire(w, x, r.ID)
			v["myRole"] = role
			v["role"] = role
			v["myAward"] = my
			v["liftOffAward"] = my
			priorHonor := int64(len(suits)) * 2
			if own {
				priorHonor += 5
			}
			v["launchAward"] = &Award{IDs: []int64{181001}, Counts: []int64{priorHonor}}
			v["settleTime"] = now * 1000
			v["recovered"] = x.Recovered
			if own && x.Recovered {
				// Recovery was already credited by the durable flight transition.
				my.IDs = append(my.IDs, 181002)
				my.Counts = append(my.Counts, 1)
			}
			v["memberCount"] = v["occupiedCount"]
			v, err = rocketMakeResultView(v)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
			s.Records = append([]map[string]any{v}, s.Records...)
			if len(s.Records) > 100 {
				s.Records = s.Records[:100]
			}
		}
		out["list"] = list
	default:
		return nil, Deny("unknown rocket operation")
	}
	if honor > 0 {
		if err = e.Grant(r, aw, 181001, honor); err != nil {
			return nil, err
		}
		s.Score += honor
		if err = e.RocketRecordMakeScore(r, s.Score); err != nil {
			return nil, err
		}
	}
	w.Members[r.ID] = rocketMakeMember{Account: r.Account, Name: fmt.Sprint(r.Attributes["7001"]), Period: s.Period, Score: s.Score, LaunchCount: s.LaunchCount}
	// Only discard flights whose every real claimant has already received assets.
	for id, x := range w.Launches {
		if now < x.End || !x.Claimed[x.Owner] {
			continue
		}
		done := true
		for _, z := range x.Seats {
			if z.PlayerID > 0 && !x.Claimed[z.PlayerID] {
				done = false
			}
		}
		if done && x.Period < s.Period {
			delete(w.Launches, id)
		}
	}
	if err = writePrivate(world, "rocket-make:world:v1", w); err != nil {
		return nil, err
	}
	if err = e.saveRocketMake(r, s); err != nil {
		return nil, err
	}
	if err = e.RocketMakeRefresh(world, r); err != nil {
		return nil, err
	}
	s, err = e.rocketMakeState(r)
	if err != nil {
		return nil, err
	}
	out["award"] = aw
	out["venueUsed"] = rocketVenue(w, r.ID, now)
	out["giantIdList"] = rocketMakeGiantIDs(s)
	out["makeRankGroup"] = 1
	out["rank"] = rocketMakeRank(w, r.ID, s.Period)
	out["score"] = s.Score
	if v, ok := out["rocket"].(map[string]any); ok {
		v["ownerScore"] = w.Members[v["ownerPlayerId"].(int64)].Score
		v["ownerLaunchCount"] = w.Members[v["ownerPlayerId"].(int64)].LaunchCount
		v["ownerRank"] = rocketMakeRank(w, v["ownerPlayerId"].(int64), s.Period)
	}
	return out, nil
}

func (e *Engine) RocketMakeUISetting(r *storage.Role, key, n int64) error {
	attr, id := key%100000, key/100000
	if Get(r, Key(2004, 8034)) == 0 {
		return Deny("rocket activity locked")
	}
	switch attr {
	case 4335, 6335:
		if id != RocketActivityID || n < 0 || n > 1 {
			return Deny("invalid rocket flag")
		}
	case 5335, 8335:
		if id != 0 || n < 0 || n > 1 {
			return Deny("invalid rocket preference")
		}
	case 7335:
		if id != 0 || n < 0 || n > e.Sec() {
			return Deny("invalid rocket shop time")
		}
	case 11335, 14335, 15335:
		if id != 0 || n != 0 && n != RocketActivityID {
			return Deny("invalid exploration preference")
		}
		if n != 0 && attr != 11335 {
			threshold := e.Config.Constants.N("ROCKET_SKIP_ANIM_UNLOCK_COUNT")
			if attr == 15335 {
				threshold = e.Config.Constants.N("ROCKET_AUTO_LAUNCH_UNLOCK_COUNT")
			}
			if threshold <= 0 || Get(r, 3335) < threshold {
				return Deny("actual exploration count required")
			}
		}
	case 16335:
		if id != RocketActivityID || n != 0 && (n < 181015 || n > 181017) {
			return Deny("invalid launch preference")
		}
	default:
		return Deny("unknown rocket preference")
	}
	r.Set(Key(attr, id), n)
	return nil
}
