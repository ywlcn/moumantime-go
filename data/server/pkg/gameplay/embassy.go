package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type EmbassyGiant struct {
	ID, Skin, Effect, Power, Work, Appoint int64
}
type EmbassyRelation struct {
	Peer, Seat, MyGiant, Started int64
	Giant                        EmbassyGiant
}
type EmbassyApplication struct {
	From, To, Giant, Seat, Expires int64
}
type EmbassyLetter struct {
	ID      string `json:"messageId" msgpack:"messageId"`
	From    int64  `json:"fromPlayerId" msgpack:"fromPlayerId"`
	To      int64  `json:"toPlayerId" msgpack:"toPlayerId"`
	Time    int64  `json:"createTime" msgpack:"createTime"`
	Content string `json:"content" msgpack:"content"`
}
type EmbassyState struct {
	Unlocked           map[int64]bool
	Relations          map[int64]EmbassyRelation
	Incoming, Outgoing map[int64]EmbassyApplication
	Cooldown           map[int64]int64
	Letters            map[int64][]EmbassyLetter
	Unread             map[int64]string
	Added, Removed     []map[string]any
	Sequence           int64
}

func ReadEmbassy(r *storage.Role) (*EmbassyState, error) {
	s, err := readPrivate[*EmbassyState](r, "embassy")
	if err != nil {
		return nil, err
	}
	if s == nil {
		s = &EmbassyState{}
	}
	if s.Unlocked == nil {
		s.Unlocked = map[int64]bool{}
	}
	if s.Relations == nil {
		s.Relations = map[int64]EmbassyRelation{}
	}
	if s.Incoming == nil {
		s.Incoming = map[int64]EmbassyApplication{}
	}
	if s.Outgoing == nil {
		s.Outgoing = map[int64]EmbassyApplication{}
	}
	if s.Cooldown == nil {
		s.Cooldown = map[int64]int64{}
	}
	if s.Letters == nil {
		s.Letters = map[int64][]EmbassyLetter{}
	}
	if s.Unread == nil {
		s.Unread = map[int64]string{}
	}
	if s.Added == nil {
		s.Added = []map[string]any{}
	}
	if s.Removed == nil {
		s.Removed = []map[string]any{}
	}
	return s, nil
}
func EmbassyFriend(r *storage.Role, peer int64) (bool, error) {
	s, err := ReadEmbassy(r)
	if err != nil {
		return false, err
	}
	_, ok := s.Relations[peer]
	return ok, nil
}

func (e *Engine) embassyInit(r *storage.Role) (*EmbassyState, error) {
	if Get(r, Key(2004, 5032)) == 0 {
		return nil, Deny("embassy locked")
	}
	s, err := ReadEmbassy(r)
	if err != nil {
		return nil, err
	}
	age := e.Config.Get("Leader", Get(r, 5001)).N("leader_age")
	for _, row := range e.Config.Tables["EmbassySeat"] {
		if row.N("cost_count") == 0 && age >= row.N("unlock_age") {
			s.Unlocked[row.N("tid")] = true
		}
	}
	for id, a := range s.Incoming {
		if a.Expires <= e.Sec() {
			delete(s.Incoming, id)
		}
	}
	for id, a := range s.Outgoing {
		if a.Expires <= e.Sec() {
			delete(s.Outgoing, id)
		}
	}
	return s, nil
}
func (e *Engine) saveEmbassy(r *storage.Role, s *EmbassyState) error {
	limit := int64(0)
	for _, row := range e.Config.Tables["EmbassyAppoint"] {
		if row.N("count") <= int64(len(s.Relations)) && row.N("tid") > limit {
			limit = row.N("tid")
		}
	}
	used := int64(0)
	for _, peer := range embassySortedIDs(s.Relations) {
		rel := s.Relations[peer]
		id := rel.Seat*1000000 + rel.Giant.ID
		if Get(r, Key(14022, id)) > 0 {
			used++
			if used > limit {
				r.Set(Key(14022, id), 0)
			}
		}
	}
	r.Set(2148, int64(len(s.Incoming)))
	r.Set(1148, int64(len(s.Added)+len(s.Removed)))
	for _, row := range e.Config.Tables["EmbassySeat"] {
		seat := row.N("tid")
		message := ""
		for peer, rel := range s.Relations {
			if rel.Seat == seat {
				message = s.Unread[peer]
			}
		}
		r.Set(Key(7148, seat), message)
		r.Set(Key(3148, seat), message != "")
	}
	return writePrivate(r, "embassy", s)
}
func embassyEmpty(s *EmbassyState) int64 {
	used := map[int64]bool{}
	for _, r := range s.Relations {
		used[r.Seat] = true
	}
	for _, a := range s.Outgoing {
		used[a.Seat] = true
	}
	var seat int64
	for id, open := range s.Unlocked {
		if open && !used[id] && (seat == 0 || id < seat) {
			seat = id
		}
	}
	return seat
}
func embassyAvailable(s *EmbassyState, id, peer int64) bool {
	for other, rel := range s.Relations {
		if other != peer && rel.MyGiant == id {
			return false
		}
	}
	for other, a := range s.Outgoing {
		if other != peer && a.Giant == id {
			return false
		}
	}
	return true
}
func (e *Engine) embassyGiant(r *storage.Role, id int64) (EmbassyGiant, error) {
	if e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 {
		return EmbassyGiant{}, Deny("envoy not owned")
	}
	effect := e.giantEffect(r, id)
	work, err := e.CurveValue(effect.N("worker_add"), max(1, Get(r, Key(2022, id))))
	if err != nil {
		return EmbassyGiant{}, err
	}
	bonus, err := e.schoolCapacity(r, id, 2)
	if err != nil {
		return EmbassyGiant{}, err
	}
	work += bonus
	appoint := int64(0)
	if effect.N("appoint_skill") > 0 {
		appoint, err = e.SkillValue(effect.N("appoint_skill"), e.Config.Get("GiantStar", Get(r, Key(8022, id))).N("appoint_skill_lv"))
		if err != nil {
			return EmbassyGiant{}, err
		}
	}
	g, err := e.combatGiant(r, id, 1)
	if err != nil {
		return EmbassyGiant{}, err
	}
	return EmbassyGiant{ID: id, Skin: g.Skin, Effect: effect.N("tid"), Power: Get(r, Key(52099, id)), Work: work, Appoint: appoint}, nil
}
func embassyNotice(self, other *storage.Role, rel EmbassyRelation, from, skin int64) map[string]any {
	return map[string]any{"fromPlayerId": from, "partnerPlayerId": other.ID, "myGiantSkinId": skin, "partnerGiantSkinId": rel.Giant.Skin}
}
func embassySortedIDs[T any](m map[int64]T) []int64 {
	ids := []int64{}
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func (e *Engine) EmbassyCommand(r, target *storage.Role, op string, args map[string]any) (any, error) {
	s, err := e.embassyInit(r)
	if err != nil {
		return nil, err
	}
	finish := func(data any) (any, error) { return data, e.saveEmbassy(r, s) }
	if op == "enterMyRoom" || op == "enterOtherRoom" {
		owner := r
		state := s
		if op == "enterOtherRoom" {
			if target == nil || Get(target, 1061) != Get(r, 1061) {
				return nil, Deny("embassy owner unavailable")
			}
			owner = target
			state, err = e.embassyInit(owner)
			if err != nil {
				return nil, err
			}
		}
		list := []any{}
		for _, row := range e.Config.Tables["EmbassySeat"] {
			id := row.N("tid")
			status := int64(-1)
			if state.Unlocked[id] {
				status = 1
			}
			entry := map[string]any{"seatId": id, "status": status, "relationPlayerId": int64(0), "giantId": int64(0), "giantPower": int64(0), "newMessageId": ""}
			for peer, a := range state.Outgoing {
				if a.Seat == id {
					entry["status"] = int64(2)
					entry["relationPlayerId"] = peer
				}
			}
			for peer, rel := range state.Relations {
				if rel.Seat == id {
					g := rel.Giant
					entry["status"] = int64(3)
					entry["relationPlayerId"] = peer
					entry["giantId"] = g.ID
					entry["giantSkinId"] = g.Skin
					entry["giantEffectTid"] = g.Effect
					entry["giantPower"] = g.Power
					entry["giantWorkCount"] = g.Work
					entry["giantAppointValue"] = g.Appoint
					if owner.ID == r.ID {
						entry["newMessageId"] = state.Unread[peer]
					}
				}
			}
			list = append(list, entry)
		}
		added, removed := []map[string]any{}, []map[string]any{}
		if op == "enterMyRoom" {
			added, removed = s.Added, s.Removed
			if clear, _ := args["clearPropData"].(bool); clear {
				s.Added = []map[string]any{}
				s.Removed = []map[string]any{}
			}
		}
		return finish(map[string]any{"seatInfoList": list, "addRelationInfoList": added, "removeRelationInfoList": removed})
	}
	if op == "getApplyList" {
		out := []any{}
		for _, id := range embassySortedIDs(s.Incoming) {
			a := s.Incoming[id]
			out = append(out, map[string]any{"fromPlayerId": a.From, "myGiantId": a.Giant, "giantId": a.Giant, "expireTime": a.Expires * 1000})
		}
		return finish(out)
	}
	if op == "selectGiantList" {
		out := []any{}
		for _, id := range embassySortedIDs(s.Relations) {
			a := s.Relations[id]
			out = append(out, map[string]any{"otherPlayerId": id, "myGiantId": a.MyGiant})
		}
		for _, id := range embassySortedIDs(s.Outgoing) {
			a := s.Outgoing[id]
			out = append(out, map[string]any{"otherPlayerId": id, "myGiantId": a.Giant})
		}
		return finish(out)
	}
	if op == "relationList" {
		ids := map[int64]bool{}
		for id := range s.Relations {
			ids[id] = true
		}
		for id := range s.Outgoing {
			ids[id] = true
		}
		for key := range r.Attributes {
			n, _ := strconv.ParseInt(key, 10, 64)
			if n >= 100000 && (n%100000 == 11067 || n%100000 == 12067) {
				ids[n/100000] = true
			}
		}
		out := []any{}
		for _, id := range embassySortedIDs(ids) {
			row := map[string]any{"otherPlayerId": id, "relationStatus": int64(1), "sendMeBlessCount": Get(r, Key(12067, id)), "receiveMyBlessCount": Get(r, Key(11067, id)), "myGiantId": int64(0)}
			if a, ok := s.Outgoing[id]; ok {
				row["relationStatus"] = int64(2)
				row["myGiantId"] = a.Giant
			}
			if rel, ok := s.Relations[id]; ok {
				row["relationStatus"] = int64(3)
				row["myGiantId"] = rel.MyGiant
				row["giantSkinId"] = rel.Giant.Skin
				row["giantEffectTid"] = rel.Giant.Effect
			}
			out = append(out, row)
		}
		return finish(out)
	}
	if op == "unlockSeat" {
		id := gameconfig.Number(args["seatId"])
		row := e.Config.Get("EmbassySeat", id)
		if row == nil {
			return nil, Deny("unknown embassy seat")
		}
		if s.Unlocked[id] {
			return finish(map[string]any{})
		}
		if e.Config.Get("Leader", Get(r, 5001)).N("leader_age") < row.N("unlock_age") {
			return nil, Deny("seat age requirement")
		}
		if err = Spend(r, row.N("cost_item"), row.N("cost_count")); err != nil {
			return nil, err
		}
		s.Unlocked[id] = true
		return finish(map[string]any{})
	}
	if target == nil || target.ID == r.ID || Get(target, 1061) != Get(r, 1061) {
		return nil, Deny("embassy target unavailable")
	}
	t, err := e.embassyInit(target)
	if err != nil {
		return nil, err
	}
	finishPair := func(data any) (any, error) {
		if err := e.saveEmbassy(target, t); err != nil {
			return nil, err
		}
		return finish(data)
	}
	for _, pair := range [][2]*storage.Role{{r, target}, {target, r}} {
		list, er := ChatBlackList(pair[0])
		if er != nil {
			return nil, er
		}
		for _, p := range list {
			if p.PlayerID == pair[1].ID && op != "removeRelation" && op != "cancelApply" && op != "rejectApply" {
				return nil, Deny("embassy target unavailable")
			}
		}
	}
	switch op {
	case "apply":
		if _, ok := s.Relations[target.ID]; ok {
			return nil, Deny("already related")
		}
		if _, ok := s.Outgoing[target.ID]; ok {
			return finishPair(map[string]any{})
		}
		need := e.Config.Constants.N("EMBASSY_NEED_BLESS_COUNT")
		if Get(r, Key(11067, target.ID)) < need || Get(r, Key(12067, target.ID)) < need {
			return nil, Deny("mutual blessing required")
		}
		if s.Cooldown[target.ID] > e.Sec() || t.Cooldown[r.ID] > e.Sec() {
			return nil, Deny("relation cooldown")
		}
		if int64(len(s.Outgoing)) >= e.Config.Constants.N("EMBASSY_MAX_APPLY_COUNT") || int64(len(t.Incoming)) >= e.Config.Constants.N("EMBASSY_MAX_APPLY_COUNT") {
			return nil, Deny("application limit")
		}
		seat := embassyEmpty(s)
		if seat == 0 || embassyEmpty(t) == 0 {
			return nil, Deny("no embassy seat")
		}
		giant := gameconfig.Number(args["myGiantId"])
		if !embassyAvailable(s, giant, target.ID) {
			return nil, Deny("envoy already dispatched")
		}
		if _, err = e.embassyGiant(r, giant); err != nil {
			return nil, err
		}
		a := EmbassyApplication{r.ID, target.ID, giant, seat, e.Sec() + e.Config.Constants.N("EMBASSY_APPLY_OVER_TIME")*3600}
		s.Outgoing[target.ID] = a
		t.Incoming[r.ID] = a
	case "cancelApply":
		delete(s.Outgoing, target.ID)
		delete(t.Incoming, r.ID)
	case "rejectApply":
		delete(s.Incoming, target.ID)
		delete(t.Outgoing, r.ID)
	case "agreeApply":
		a, ok := s.Incoming[target.ID]
		b, other := t.Outgoing[r.ID]
		if !ok || !other || a != b || a.Expires <= e.Sec() {
			return nil, Deny("application expired")
		}
		if _, ok := s.Relations[target.ID]; ok {
			return nil, Deny("already related")
		}
		seat := embassyEmpty(s)
		if seat == 0 {
			return nil, Deny("no embassy seat")
		}
		my := gameconfig.Number(args["myGiantId"])
		if !embassyAvailable(s, my, target.ID) || !embassyAvailable(t, a.Giant, r.ID) {
			return nil, Deny("envoy already dispatched")
		}
		own, err := e.embassyGiant(r, my)
		if err != nil {
			return nil, err
		}
		peer, err := e.embassyGiant(target, a.Giant)
		if err != nil {
			return nil, err
		}
		ours := EmbassyRelation{target.ID, seat, my, e.Sec(), peer}
		theirs := EmbassyRelation{r.ID, a.Seat, a.Giant, e.Sec(), own}
		s.Relations[target.ID] = ours
		t.Relations[r.ID] = theirs
		delete(s.Incoming, target.ID)
		delete(t.Outgoing, r.ID)
		delete(s.Outgoing, target.ID)
		delete(t.Incoming, r.ID)
		s.Added = append(s.Added, embassyNotice(r, target, ours, target.ID, own.Skin))
		t.Added = append(t.Added, embassyNotice(target, r, theirs, target.ID, peer.Skin))
	case "removeRelation":
		ours, ok := s.Relations[target.ID]
		theirs, other := t.Relations[r.ID]
		if !ok || !other {
			return nil, Deny("relation missing")
		}
		if err = e.SettleProduction(r); err != nil {
			return nil, err
		}
		if err = e.SettleProduction(target); err != nil {
			return nil, err
		}
		r.Set(Key(14022, ours.Seat*1000000+ours.Giant.ID), 0)
		target.Set(Key(14022, theirs.Seat*1000000+theirs.Giant.ID), 0)
		s.Removed = append(s.Removed, embassyNotice(r, target, ours, r.ID, theirs.Giant.Skin))
		t.Removed = append(t.Removed, embassyNotice(target, r, theirs, r.ID, ours.Giant.Skin))
		delete(s.Relations, target.ID)
		delete(t.Relations, r.ID)
		delete(s.Unread, target.ID)
		delete(t.Unread, r.ID)
		until := e.Sec() + e.Config.Constants.N("EMBASSY_REMOVE_RELATION_CD")*3600
		s.Cooldown[target.ID] = until
		t.Cooldown[r.ID] = until
	case "changeGiant":
		id := gameconfig.Number(args["myNewGiant"])
		if !embassyAvailable(s, id, target.ID) {
			return nil, Deny("envoy already dispatched")
		}
		snap, err := e.embassyGiant(r, id)
		if err != nil {
			return nil, err
		}
		if rel, ok := s.Relations[target.ID]; ok {
			if rel.MyGiant == id {
				return finishPair(map[string]any{})
			}
			peer, ok := t.Relations[r.ID]
			if !ok {
				return nil, Deny("relation inconsistent")
			}
			if err = e.SettleProduction(target); err != nil {
				return nil, err
			}
			target.Set(Key(14022, peer.Seat*1000000+peer.Giant.ID), 0)
			rel.MyGiant = id
			peer.Giant = snap
			s.Relations[target.ID] = rel
			t.Relations[r.ID] = peer
		} else if a, ok := s.Outgoing[target.ID]; ok {
			a.Giant = id
			s.Outgoing[target.ID] = a
			t.Incoming[r.ID] = a
		} else {
			return nil, Deny("no envoy relation")
		}
	case "writeMessage":
		if _, ok := s.Relations[target.ID]; !ok {
			return nil, Deny("relation required")
		}
		if _, ok := t.Relations[r.ID]; !ok {
			return nil, Deny("relation required")
		}
		content, _ := args["content"].(string)
		if !utf8.ValidString(content) || strings.TrimSpace(content) == "" || int64(utf8.RuneCountInString(content)) > e.Config.Constants.N("EMBASSY_LETTER_CONTENT_MAX") {
			return nil, Deny("invalid letter content")
		}
		for _, letter := range s.Letters[target.ID] {
			if letter.From == r.ID && letter.Content == content && letter.Time >= e.Sec()*1000-60000 {
				return finishPair(map[string]any{})
			}
		}
		if err = Spend(r, e.Config.Constants.N("EMBASSY_WRITE_MESSAGE_COST_ITEM"), e.Config.Constants.N("EMBASSY_WRITE_MESSAGE_COST_NUM")); err != nil {
			return nil, err
		}
		s.Sequence++
		letter := EmbassyLetter{fmt.Sprintf("%d-%d", r.ID, s.Sequence), r.ID, target.ID, e.Sec() * 1000, content}
		limit := int(e.Config.Constants.N("EMBASSY_SHOW_MAX_MESSAGE"))
		if limit < 1 {
			return nil, Deny("invalid letter limit")
		}
		for _, p := range []struct {
			s    *EmbassyState
			peer int64
		}{{s, target.ID}, {t, r.ID}} {
			list := append(p.s.Letters[p.peer], letter)
			if len(list) > limit {
				list = list[len(list)-limit:]
			}
			p.s.Letters[p.peer] = list
		}
		t.Unread[r.ID] = letter.ID
	case "readMessage":
		id, _ := args["messageId"].(string)
		for _, letter := range s.Letters[target.ID] {
			if letter.ID == id && letter.To == r.ID {
				if s.Unread[target.ID] == id {
					delete(s.Unread, target.ID)
				}
				return finishPair(letter)
			}
		}
		return nil, Deny("letter unavailable")
	case "messageRecordList", "otherMessageRecordList":
		owner, peer, st := r, target.ID, s
		if op == "otherMessageRecordList" {
			owner, peer, st = target, r.ID, t
			if gameconfig.Number(args["otherPlayerId"]) != r.ID {
				return nil, Deny("private letter participants required")
			}
		}
		rel, ok := st.Relations[peer]
		if !ok || rel.Seat != gameconfig.Number(args["seatId"]) {
			return nil, Deny("letter seat mismatch")
		}
		list := st.Letters[peer]
		if list == nil {
			list = []EmbassyLetter{}
		}
		if owner.ID == r.ID {
			delete(st.Unread, peer)
		}
		return finishPair(map[string]any{"msgRecordList": list})
	default:
		return nil, Deny("unsupported embassy operation")
	}
	return finishPair(map[string]any{})
}
