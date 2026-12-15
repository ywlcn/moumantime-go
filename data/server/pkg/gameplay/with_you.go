package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const WithYouActivityID int64 = 838

type withYouMember struct {
	Account                                 string
	ID, Server, Partner, Score, Times, Last int64
	Incoming, Outgoing                      map[int64]bool
	Spots                                   []int64
}
type withYouWorld struct {
	Period  int64
	Members map[int64]*withYouMember
}

func WithYouWorldInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000838, Account: account, Attributes: map[string]any{}}
}
func (e *Engine) withYouWorld(w *storage.Role) (*withYouWorld, error) {
	s, err := readPrivate[*withYouWorld](w, "with-you:v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	if s == nil || s.Period != p {
		s = &withYouWorld{Period: p, Members: map[int64]*withYouMember{}}
	}
	return s, nil
}
func (e *Engine) WithYouPeer(w *storage.Role, actor int64, op string, a gameconfig.Row) (string, error) {
	s, err := e.withYouWorld(w)
	if err != nil {
		return "", err
	}
	id := int64(0)
	if op == "accept" {
		id = a.N("inviter")
	} else if m := s.Members[actor]; m != nil {
		id = m.Partner
	}
	if m := s.Members[id]; m != nil {
		return m.Account, nil
	}
	return "", nil
}
func withYouDefinition() ActivityDefinition {
	return activityDefinitionByID(838)
}
func decorateWithYou(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, p := range [][2]string{{"WITH_YOU_MAX_INVITE_NUM", "20"}, {"WITH_YOU_GO_SCORE", "10"}, {"WITH_YOU_TRAVEL_GO_TEN_NEED_TIMES", "10"}, {"WITH_YOU_TRAVEL_SERENDIPITY_MUST_TIMES", "5"}, {"WITH_YOU_TRAVEL_GO_SKIP_DONG_HUA_NEED_TIMES", "10"}, {"WITH_YOU_MAX_RECOMMENDED_NUM", "20"}, {"WITH_YOU_TRAVEL_COST", "137002=1"}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	cc["paramConfig"] = params
	spots := []any{}
	for i := int64(1); i <= 7; i++ {
		spots = append(spots, map[string]any{"id": i, "spot": i, "weight": 1, "reward": "101000=1|137008=1"})
	}
	raw, _ := json.Marshal(map[string]any{"t_s_activity_with_you_spot": spots})
	dc["uniqueConfig"] = string(raw)
	for _, v := range cc["mallConfig"].([]any) {
		row := v.(map[string]any)
		m := row["mallTempMsg"].(map[string]any)
		id := m["id"].(int64)
		if id == 1 {
			row["fundParam"] = "0|7|0|1"
			m["name"] = "普通奖励"
		} else if id == 3 {
			m["name"] = "高级奖励"
			m["oldPrice"] = "20"
		} else if id == 4 {
			m["name"] = "豪华奖励"
			m["oldPrice"] = "50"
		}
	}
}
func withYouView(s *withYouWorld, m *withYouMember) any {
	if m == nil {
		return nil
	}
	total := m.Score
	if p := s.Members[m.Partner]; p != nil {
		total += p.Score
	}
	in, out := map[string]int64{}, map[string]int64{}
	for id := range m.Incoming {
		if p := s.Members[id]; p != nil && p.Partner == 0 {
			in[fmt.Sprint(id)] = p.Score
		}
	}
	for id := range m.Outgoing {
		if p := s.Members[id]; p != nil && p.Partner == 0 {
			out[fmt.Sprint(id)] = p.Score
		}
	}
	return map[string]any{"playerId": m.ID, "lover": m.Partner, "score": m.Score, "total": total, "inviters": in, "invitees": out, "spots": m.Spots}
}
func (e *Engine) WithYouSnapshot(w *storage.Role, id int64) (any, error) {
	s, err := e.withYouWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[id]
	var p *withYouMember
	if m != nil {
		p = s.Members[m.Partner]
	}
	return map[string]any{"me": withYouView(s, m), "lover": withYouView(s, p)}, nil
}
func WithYouWorldAccount(server int64) string { return fmt.Sprintf("\x00system/with-you/%d", server) }
func (e *Engine) WithYouLoginProject(w, r *storage.Role) error {
	s, err := e.withYouWorld(w)
	if err != nil {
		return err
	}
	if s.Members[r.ID] == nil {
		r.Set(Key(4144, 838), false)
		r.Set(Key(7144, 838), 0)
		r.Set(Key(8144, 838), 0)
		r.Set(11144, 0)
		return nil
	}
	return e.withYouProject(s, r)
}
func (e *Engine) WithYouViews(w *storage.Role) (map[string]any, error) {
	s, err := e.withYouWorld(w)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, m := range s.Members {
		out[m.Account] = map[string]any{"me": withYouView(s, m), "lover": withYouView(s, s.Members[m.Partner])}
	}
	return out, nil
}
func (e *Engine) withYouProject(s *withYouWorld, r *storage.Role) error {
	m := s.Members[r.ID]
	if m == nil {
		return nil
	}
	total := m.Score
	if p := s.Members[m.Partner]; p != nil {
		total += p.Score
	}
	r.Set(Key(4144, 838), true)
	r.Set(Key(7144, 838), m.Times)
	r.Set(Key(8144, 838), m.Last)
	r.Set(11144, total)
	p, err := e.activityProgress(r, 838)
	if err != nil {
		return err
	}
	p.Score = total
	// Type 1 conditions read stored progress rather than their attribute binding.
	p.Progress[1] = total
	p.Joined = true
	return saveActivityProgress(r, 838, p)
}

// Caller locks world, actor and the current partner together. All state and
// assets commit in Store.TransactionMany before any peer notification.
func (e *Engine) WithYou(w, r, peer *storage.Role, op string, a gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 838); err != nil {
		return nil, err
	}
	s, err := e.withYouWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[r.ID]
	if m == nil {
		if op != "firstEnter" {
			return nil, Deny("enter activity first")
		}
		if !e.activityOpen() {
			return nil, Deny("activity settled")
		}
		m = &withYouMember{Account: r.Account, ID: r.ID, Server: Get(r, 1061), Incoming: map[int64]bool{}, Outgoing: map[int64]bool{}, Spots: []int64{}}
		s.Members[r.ID] = m
	}
	if m.Account != r.Account {
		return nil, Deny("with-you identity changed")
	}
	var p *withYouMember
	if m.Partner != 0 {
		p = s.Members[m.Partner]
		if p == nil || peer == nil || peer.ID != p.ID || peer.Account != p.Account {
			return nil, Deny("partner changed; retry")
		}
	}
	read := op == "firstEnter" || op == "suggest" || op == "search"
	if !read && !e.activityOpen() {
		return nil, Deny("activity settled")
	}
	var result any = map[string]any{}
	switch op {
	case "firstEnter":
	case "suggest":
		size := a.N("size")
		single, ok := a["singledog"].(bool)
		if !ok || size < 1 || size > 40 {
			return nil, Deny("invalid recommendation size")
		}
		members := []*withYouMember{}
		for _, v := range s.Members {
			if v.Server != m.Server || (single && (v.ID == r.ID || v.Partner != 0)) || (!single && v.Partner != 0 && v.ID > v.Partner) {
				continue
			}
			members = append(members, v)
		}
		sort.Slice(members, func(i, j int) bool {
			a, b := members[i], members[j]
			sa, sb := a.Score, b.Score
			if p := s.Members[a.Partner]; p != nil {
				sa += p.Score
			}
			if p := s.Members[b.Partner]; p != nil {
				sb += p.Score
			}
			if sa == sb {
				return a.ID < b.ID
			}
			return sa > sb
		})
		out := []any{}
		for _, v := range members {
			if int64(len(out)) == size {
				break
			}
			out = append(out, withYouView(s, v))
		}
		result = map[string]any{"members": out}
	case "search":
		target := s.Members[a.N("playerId")]
		if target != nil && target.Server != m.Server {
			target = nil
		}
		result = map[string]any{"target": withYouView(s, target)}
	case "invite":
		v := s.Members[a.N("invitee")]
		if v == nil || v.ID == m.ID || v.Server != m.Server || v.Partner != 0 || m.Partner != 0 {
			return nil, Deny("invite unavailable")
		}
		if m.Outgoing[v.ID] {
			delete(m.Outgoing, v.ID)
			delete(v.Incoming, m.ID)
		} else {
			if len(m.Outgoing) >= 20 || len(v.Incoming) >= 20 {
				return nil, Deny("invitation limit")
			}
			m.Outgoing[v.ID] = true
			v.Incoming[m.ID] = true
		}
	case "reject":
		ids, ok := a["invitee"].([]int64)
		if !ok || len(ids) == 0 || len(ids) > 20 {
			return nil, Deny("invalid rejection list")
		}
		for _, id := range ids {
			if !m.Incoming[id] {
				return nil, Deny("invitation missing")
			}
		}
		for _, id := range ids {
			delete(m.Incoming, id)
			if v := s.Members[id]; v != nil {
				delete(v.Outgoing, m.ID)
			}
		}
	case "accept":
		v := s.Members[a.N("inviter")]
		if v == nil || v.Partner != 0 || m.Partner != 0 || !m.Incoming[v.ID] || v.Server != m.Server || peer == nil || peer.ID != v.ID || peer.Account != v.Account {
			return nil, Deny("invitation changed")
		}
		m.Partner = v.ID
		v.Partner = m.ID
		p = v
		for _, x := range []*withYouMember{m, v} {
			for id := range x.Incoming {
				if z := s.Members[id]; z != nil {
					delete(z.Outgoing, x.ID)
				}
			}
			for id := range x.Outgoing {
				if z := s.Members[id]; z != nil {
					delete(z.Incoming, x.ID)
				}
			}
			x.Incoming = map[int64]bool{}
			x.Outgoing = map[int64]bool{}
		}
	case "go":
		ten, ok := a["ten"].(bool)
		if !ok {
			return nil, Deny("invalid travel mode")
		}
		n := int64(1)
		if ten {
			if m.Times < 10 {
				return nil, Deny("ten travel locked")
			}
			n = 10
		}
		if m.Times > 100000-n || len(m.Spots)+int(n) > 100 {
			return nil, Deny("claim adventures first")
		}
		if err := Spend(r, 137002, n); err != nil {
			return nil, err
		}
		award := NewAward()
		spots := []int64{}
		for i := int64(0); i < n; i++ {
			v, err := randomBelow(7)
			if err != nil {
				return nil, err
			}
			m.Last = v + 1
			m.Times++
			m.Score += 10
			spots = append(spots, m.Last)
			if m.Times%5 == 0 {
				m.Spots = append(m.Spots, m.Last)
			}
			if err := e.Grant(r, award, 101000, 1); err != nil {
				return nil, err
			}
			if err := e.Grant(r, award, 137008, 1); err != nil {
				return nil, err
			}
		}
		if err := e.withYouTaskEvent(r, 1, n); err != nil {
			return nil, err
		}
		result = map[string]any{"spots": spots, "score": n * 10, "award": award}
	case "claimSerendipity":
		if a.N("size") != int64(len(m.Spots)) || len(m.Spots) == 0 {
			return nil, Deny("adventure changed")
		}
		award := NewAward()
		if err := e.Grant(r, award, 101000, 5); err != nil {
			return nil, err
		}
		m.Spots = m.Spots[:len(m.Spots)-1]
		if err := e.withYouTaskEvent(r, 2, 1); err != nil {
			return nil, err
		}
		result = map[string]any{"awardData": award}
	default:
		return nil, Deny("unknown with-you operation")
	}
	if err = e.withYouProject(s, r); err != nil {
		return nil, err
	}
	if p != nil {
		if err = e.withYouProject(s, peer); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(w, "with-you:v1", s); err != nil {
		return nil, err
	}
	if op == "firstEnter" {
		return e.WithYouSnapshot(w, r.ID)
	}
	return result, nil
}
