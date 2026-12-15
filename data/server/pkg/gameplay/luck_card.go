package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

type luckMember struct {
	RecordRed                                                    bool
	Account, Name                                                string
	ID, Server, Draw, Day, DailyExchange, TotalExchange, Release int64
	Cards, Converted                                             map[int64]int64
	Awards, Tasks                                                map[int64]bool
	Alerts                                                       []map[string]any
}
type LuckCardPair struct {
	ID  int64 `json:"id"`
	Num int64 `json:"num"`
}
type luckOffer struct {
	ID, Player, Other, Kind, Expires, Status int64
	Need                                     LuckCardPair
	Provide                                  []LuckCardPair
}
type luckWorld struct {
	Period, Serial int64
	Members        map[int64]*luckMember
	Offers         map[int64]*luckOffer
}

func LuckCardWorldAccount(server int64) string { return fmt.Sprintf("\x00system/luck-card/%d", server) }
func LuckCardWorldInitial(acc string) *storage.Role {
	return &storage.Role{ID: 9000000000857, Account: acc, Attributes: map[string]any{}}
}
func (e *Engine) luckWorld(w *storage.Role) (*luckWorld, error) {
	s, err := readPrivate[*luckWorld](w, "luck-card:v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	if s == nil || s.Period != p {
		s = &luckWorld{Period: p, Members: map[int64]*luckMember{}, Offers: map[int64]*luckOffer{}}
	}
	return s, nil
}
func (e *Engine) luckDay(m *luckMember) {
	d := (e.Sec() + 28800) / 86400
	if d != m.Day {
		m.Day = d
		m.DailyExchange = 0
		m.Release = 0
	}
}
func luckIDs(m map[int64]bool) []int64 {
	x := []int64{}
	for id, yes := range m {
		if yes {
			x = append(x, id)
		}
	}
	sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
	return x
}
func (e *Engine) luckAvailable(s *luckWorld, m *luckMember, id int64) int64 {
	n := m.Cards[id]
	for _, o := range s.Offers {
		if o.Player == m.ID && o.Status == 1 && o.Expires > e.Sec() {
			for _, p := range o.Provide {
				if p.ID == id {
					n -= p.Num
				}
			}
		}
	}
	return n
}
func (e *Engine) luckCards(s *luckWorld, m *luckMember) []LuckCardPair {
	out := []LuckCardPair{}
	for _, id := range luckCardIDs {
		if _, seen := m.Cards[id]; seen {
			out = append(out, LuckCardPair{id, e.luckAvailable(s, m, id)})
		}
	}
	return out
}
func (e *Engine) luckExpire(s *luckWorld) {
	for _, o := range s.Offers {
		if o.Status == 1 && o.Expires <= e.Sec() {
			o.Status = 5
		}
	}
}
func (e *Engine) luckNextExpiry(s *luckWorld, id int64) int64 {
	x := int64(0)
	for _, o := range s.Offers {
		if o.Player == id && o.Status == 1 && o.Expires > e.Sec() && (x == 0 || o.Expires < x) {
			x = o.Expires
		}
	}
	return x
}
func (e *Engine) LuckCardProject(r *storage.Role) error {
	state, err := readPrivate[[]int64](r, "luck-card-projection")
	if err != nil {
		return err
	}
	p, _, _ := e.activityPeriod()
	if len(state) != 3 || state[0] != p {
		state = []int64{p, 0, 0}
		r.Set(2141, false)
		r.Set(3141, 0)
		if err := writePrivate(r, "luck-card-projection", state); err != nil {
			return err
		}
	}
	r.Set(1141, state[1])
	progress, err := e.activityProgress(r, 857)
	if err != nil {
		return err
	}
	progress.Progress[1] = state[2]
	progress.Progress[2] = state[2]
	progress.Score = state[2]
	return saveActivityProgress(r, 857, progress)
}
func (e *Engine) luckProject(r *storage.Role, m *luckMember) error {
	p, _, _ := e.activityPeriod()
	r.Set(1141, m.Draw)
	r.Set(3141, 857)
	if err := writePrivate(r, "luck-card-projection", []int64{p, m.Draw, int64(len(m.Cards))}); err != nil {
		return err
	}
	return e.LuckCardProject(r)
}
func (e *Engine) LuckCardUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 857); err != nil {
		return err
	}
	state, err := readPrivate[[]int64](r, "luck-card-projection")
	if err != nil {
		return err
	}
	period, _, _ := e.activityPeriod()
	if len(state) != 3 || state[0] != period {
		return Deny("enter card activity first")
	}
	switch id {
	case 1141:
		if value != state[1] {
			return Deny("draw count acknowledgement mismatch")
		}
	case 2141:
		if value < 0 || value > 1 || value == 1 && state[1] < 5 {
			return Deny("draw animation skip locked")
		}
		r.Set(id, value != 0)
		return nil
	case 3141:
		if value != 857 {
			return Deny("activity acknowledgement mismatch")
		}
	default:
		return Deny("card state not writable")
	}
	r.Set(id, value)
	return nil
}
func (e *Engine) LuckCardSnapshot(w, r *storage.Role) (map[string]any, error) {
	s, err := e.luckWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[r.ID]
	if m == nil {
		return nil, nil
	}
	e.luckDay(m)
	groups := []any{}
	for _, id := range luckCardIDs {
		g := luckCardGroup(id)
		if id%1000 == 1 {
			groups = append(groups, map[string]any{"groupId": g, "num": m.Converted[g]})
		}
	}
	return map[string]any{"awardLittlePeopleIdList": luckIDs(m.Tasks), "groupAwardNumInfoList": groups, "cardList": e.luckCards(s, m), "awardCardIdList": luckIDs(m.Awards), "baoZhuNum": Get(r, Key(13005, 128001)), "changeRecordRed": m.RecordRed, "privateChangeRed": e.luckHasPrivate(s, m.ID), "cardChangeList": e.luckCards(s, m), "alertCardList": m.Alerts, "dailyExchange": m.DailyExchange, "totalExchange": m.TotalExchange, "releaseNum": m.Release, "lastCardExpire": e.luckNextExpiry(s, m.ID)}, nil
}
func (e *Engine) luckHasPrivate(s *luckWorld, id int64) bool {
	for _, o := range s.Offers {
		if o.Kind == 2 && o.Other == id && o.Status == 1 && o.Expires > e.Sec() {
			return true
		}
	}
	return false
}
func (e *Engine) LuckCardAccounts(w *storage.Role) (map[int64]string, error) {
	s, err := e.luckWorld(w)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for id, m := range s.Members {
		out[id] = m.Account
	}
	return out, nil
}

func (e *Engine) LuckCardPeer(w *storage.Role, op string, a gameconfig.Row) (string, error) {
	s, err := e.luckWorld(w)
	if err != nil {
		return "", err
	}
	id := int64(0)
	if op == "exChange" {
		if o := s.Offers[a.N("id")]; o != nil {
			id = o.Player
		}
	} else if op == "release" {
		id = a.N("otherPlayerId")
	}
	if m := s.Members[id]; m != nil {
		return m.Account, nil
	}
	return "", nil
}
func (e *Engine) LuckCardProjectFromWorld(w, r *storage.Role) error {
	s, err := e.luckWorld(w)
	if err != nil {
		return err
	}
	if m := s.Members[r.ID]; m != nil {
		if m.Account != r.Account || m.Server != Get(r, 1061) {
			return Deny("card participant identity changed")
		}
		return e.luckProject(r, m)
	}
	return e.LuckCardProject(r)
}
func luckOfferView(o *luckOffer) any {
	return map[string]any{"id": o.ID, "playerId": o.Player, "otherPlayerId": o.Other, "needCard": o.Need, "provideCardList": o.Provide, "expireTime": o.Expires, "status": o.Status, "type": o.Kind}
}

// All cards, reservations and exchanges are in one persisted world record.
// Caller atomically locks it with the actor role's physical inventory/receipt.
func (e *Engine) LuckCard(w, r *storage.Role, op string, a gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 857); err != nil {
		return nil, err
	}
	s, err := e.luckWorld(w)
	if err != nil {
		return nil, err
	}
	e.luckExpire(s)
	m := s.Members[r.ID]
	if m == nil {
		if op != "enter" && op != "awardFire" {
			return nil, Deny("enter card activity first")
		}
		if len(s.Members) >= 1000 {
			return nil, Deny("activity participant capacity reached")
		}
		m = &luckMember{Account: r.Account, ID: r.ID, Server: Get(r, 1061), Cards: map[int64]int64{}, Converted: map[int64]int64{}, Awards: map[int64]bool{}, Tasks: map[int64]bool{}, Alerts: []map[string]any{}}
		s.Members[r.ID] = m
	}
	if m.Account != r.Account || m.Server != Get(r, 1061) {
		return nil, Deny("card identity changed")
	}
	m.Name, _ = r.Attributes["7001"].(string)
	e.luckDay(m)
	if !e.activityOpen() && op != "enter" && op != "list" && op != "useAbleCardList" && op != "cancelExchange" && op != "refuseExchange" {
		return nil, Deny("activity settled")
	}
	var out any = map[string]any{}
	award := NewAward()
	switch op {
	case "enter":
		out = map[string]any{"alertCardList": m.Alerts, "dailyExchange": m.DailyExchange, "totalExchange": m.TotalExchange, "releaseNum": m.Release, "lastCardExpire": e.luckNextExpiry(s, m.ID)}
	case "openFire":
		if a.N("num") != 1 || m.Draw >= 100000 {
			return nil, Deny("invalid draw count")
		}
		if err := Spend(r, 128001, 1); err != nil {
			return nil, err
		}
		draw := []int64{}
		for i := 0; i < 3; i++ {
			roll, er := randomBelow(100)
			if er != nil {
				return nil, er
			}
			q := int64(1)
			for _, weight := range []int64{50, 25, 15, 8, 2} {
				if roll < weight {
					break
				}
				roll -= weight
				q++
			}
			typ, er := randomBelow(3)
			if er != nil {
				return nil, er
			}
			pool := []int64{}
			for _, id := range luckCardIDs {
				if id/10000 == q && id/1000%10 == typ+1 {
					pool = append(pool, id)
				}
			}
			n, er := randomBelow(int64(len(pool)))
			if er != nil {
				return nil, er
			}
			id := pool[n]
			m.Cards[id]++
			draw = append(draw, id)
		}
		m.Draw++
		out = map[string]any{"list": draw}
	case "awardCard":
		id := a.N("id")
		if _, seen := m.Cards[id]; !seen || !luckCardValid(id) || m.Awards[id] {
			return nil, Deny("card reward unavailable")
		}
		if err := e.Grant(r, award, 101000, id/10000); err != nil {
			return nil, err
		}
		m.Awards[id] = true
		out = map[string]any{"awardData": award}
	case "awardGroup":
		g := a.N("groupId")
		ids := []int64{}
		for _, id := range luckCardIDs {
			if luckCardGroup(id) == g {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 || m.Converted[g] >= 5 {
			return nil, Deny("set unavailable")
		}
		for _, id := range ids {
			if e.luckAvailable(s, m, id) < 1 {
				return nil, Deny("set cards insufficient or reserved")
			}
		}
		for _, id := range ids {
			m.Cards[id]--
		}
		if err := e.Grant(r, award, 101000, g/10*10); err != nil {
			return nil, err
		}
		m.Converted[g]++
		out = map[string]any{"awardNum": m.Converted[g], "awardData": award}
	case "awardFire":
		id := a.N("id")
		day := (e.Sec()-s.Period)/86400 + 1
		if id != day || id < 1 || id > 6 || m.Tasks[id] {
			return nil, Deny("visitor gift unavailable")
		}
		if err := e.Grant(r, award, 128001, 1); err != nil {
			return nil, err
		}
		m.Tasks[id] = true
		out = map[string]any{"idList": luckIDs(m.Tasks), "awardData": award}
	case "useAbleCardList":
		out = map[string]any{"cardList": e.luckCards(s, m), "lastCardExpire": e.luckNextExpiry(s, m.ID)}
	case "release":
		kind, other := a.N("type"), a.N("otherPlayerId")
		need, ok := a["needCard"].(LuckCardPair)
		offer, ok2 := a["provideCardList"].([]LuckCardPair)
		if !ok || !ok2 || !luckCardValid(need.ID) || need.Num != 1 || len(offer) < 1 || len(offer) > 3 || (kind != 1 && kind != 2) || kind == 1 && other != 0 {
			return nil, Deny("invalid exchange offer")
		}
		if kind == 2 {
			p := s.Members[other]
			if p == nil || p.ID == m.ID || p.Server != m.Server {
				return nil, Deny("private recipient unavailable")
			}
		}
		if m.Release >= 10 || len(s.Offers) >= 10000 {
			return nil, Deny("daily release capacity reached")
		}
		seen := map[int64]bool{}
		for _, c := range offer {
			if c.Num != 1 || !luckCardValid(c.ID) || c.ID == need.ID || seen[c.ID] || c.ID/10000 != need.ID/10000 || e.luckAvailable(s, m, c.ID) < 1 {
				return nil, Deny("offered card unavailable")
			}
			seen[c.ID] = true
		}
		if kind == 2 {
			pending := 0
			for _, o := range s.Offers {
				if o.Kind == 2 && o.Other == other && o.Status == 1 {
					pending++
				}
			}
			if pending >= 20 {
				return nil, Deny("recipient exchange inbox full")
			}
		}
		s.Serial++
		id := s.Period*1000 + s.Serial
		_, end, _ := e.activityPeriod()
		expires := e.Sec() + 86400
		if expires > end {
			expires = end
		}
		s.Offers[id] = &luckOffer{ID: id, Player: m.ID, Other: other, Kind: kind, Expires: expires, Status: 1, Need: need, Provide: offer}
		m.Release++
		out = map[string]any{"lastCardExpire": e.luckNextExpiry(s, m.ID)}
	case "cancelExchange", "refuseExchange":
		o := s.Offers[a.N("id")]
		if o == nil || o.Status != 1 {
			return nil, Deny("offer no longer active")
		}
		if op == "cancelExchange" {
			if o.Player != m.ID {
				return nil, Deny("not offer owner")
			}
			o.Status = 3
		} else {
			if o.Kind != 2 || o.Other != m.ID {
				return nil, Deny("not private recipient")
			}
			o.Status = 4
		}
	case "exChange":
		o := s.Offers[a.N("id")]
		need, ok := a["needCard"].(LuckCardPair)
		provide, ok2 := a["provideCard"].(LuckCardPair)
		if o == nil || o.Status != 1 || o.Expires <= e.Sec() || o.Player == m.ID || o.Kind == 2 && o.Other != m.ID || !ok || !ok2 || provide != o.Need {
			return nil, Deny("exchange unavailable")
		}
		owner := s.Members[o.Player]
		if owner == nil || owner.Server != m.Server {
			return nil, Deny("exchange owner unavailable")
		}
		e.luckDay(owner)
		chosen := false
		for _, c := range o.Provide {
			chosen = chosen || c == need
		}
		if !chosen || e.luckAvailable(s, m, provide.ID) < 1 || owner.Cards[need.ID] < 1 {
			return nil, Deny("exchange cards unavailable")
		}
		if m.DailyExchange >= 10 || owner.DailyExchange >= 10 || m.TotalExchange >= 50 || owner.TotalExchange >= 50 {
			return nil, Deny("exchange limit reached")
		}
		m.Cards[provide.ID]--
		owner.Cards[provide.ID]++
		owner.Cards[need.ID]--
		m.Cards[need.ID]++
		o.Status = 2
		o.Other = m.ID
		o.Provide = []LuckCardPair{need}
		m.DailyExchange++
		m.TotalExchange++
		owner.DailyExchange++
		owner.TotalExchange++
		v := map[string]any{"name": owner.Name, "id": need.ID}
		m.RecordRed = true
		owner.RecordRed = true
		owner.Alerts = append(owner.Alerts, map[string]any{"name": m.Name, "id": provide.ID})
		if len(owner.Alerts) > 50 {
			owner.Alerts = owner.Alerts[len(owner.Alerts)-50:]
		}
		out = map[string]any{"alterCardData": v}
	case "list":
		kind := a.N("type")
		filter, ok := a["cardIdList"].([]int64)
		if !ok || kind < 1 || kind > 3 {
			return nil, Deny("invalid exchange query")
		}
		for _, id := range filter {
			if !luckCardValid(id) {
				return nil, Deny("unknown card filter")
			}
		}
		ids := []int64{}
		for id := range s.Offers {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
		list := []any{}
		for _, id := range ids {
			o := s.Offers[id]
			visible := kind == 1 && o.Kind == 1 && o.Status == 1 || kind == 2 && o.Kind == 2 && o.Status == 1 && (o.Player == m.ID || o.Other == m.ID) || kind == 3 && o.Status != 1 && (o.Player == m.ID || o.Other == m.ID)
			if !visible {
				continue
			}
			match := len(filter) == 0
			for _, card := range filter {
				match = match || o.Need.ID == card
				for _, p := range o.Provide {
					match = match || p.ID == card
				}
			}
			if match {
				list = append(list, luckOfferView(o))
			}
			if len(list) >= 50 {
				break
			}
		}
		if kind == 3 {
			m.Alerts = []map[string]any{}
			m.RecordRed = false
		}
		out = map[string]any{"list": list}
	case "searchPlayer":
		text, _ := a["searchKey"].(string)
		text = strings.TrimSpace(text)
		if text == "" || a.N("serverId") != m.Server {
			return nil, Deny("invalid player search")
		}
		ids := []int64{}
		for id := range s.Members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		var found *luckMember
		for _, id := range ids {
			p := s.Members[id]
			if p.Server == m.Server && (fmt.Sprint(id) == text || p.Name == text) {
				found = p
				break
			}
		}
		if found == nil {
			return nil, Deny("player not found")
		}
		out = map[string]any{"playerId": found.ID, "collectNum": len(found.Cards)}
	default:
		return nil, Deny("unknown card operation")
	}
	if err := e.luckProject(r, m); err != nil {
		return nil, err
	}
	if err := writePrivate(w, "luck-card:v1", s); err != nil {
		return nil, err
	}
	return out, nil
}
