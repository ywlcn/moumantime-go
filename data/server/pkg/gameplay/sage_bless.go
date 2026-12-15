package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode/utf8"
)

type SageBlessEntry struct {
	ID      int64          `json:"blessId"`
	Role    int64          `json:"roleId"`
	Server  int64          `json:"server"`
	Desc    string         `json:"desc"`
	Titles  []int64        `json:"titleList"`
	Likes   map[int64]bool `json:"likes"`
	Claims  map[int64]bool `json:"claims"`
	Total   int64          `json:"total"`
	Settled bool           `json:"settled"`
}
type SageBlessWorld struct {
	Last    int64                     `json:"last"`
	Entries map[int64]*SageBlessEntry `json:"entries"`
}

func readSageBless(world *storage.Role) (*SageBlessWorld, error) {
	v, err := readPrivate[*SageBlessWorld](world, "sage:bless")
	if v == nil {
		v = &SageBlessWorld{}
	}
	if v.Entries == nil {
		v.Entries = map[int64]*SageBlessEntry{}
	}
	return v, err
}
func sageBlessInfo(b *SageBlessEntry) any {
	return map[string]any{"blessId": b.ID, "roleId": b.Role, "desc": b.Desc, "titleList": b.Titles, "likeCount": len(b.Likes)}
}
func (e *Engine) SageBless(world, r *storage.Role, op string, id int64, skip bool, desc string) (any, error) {
	v, err := readSageBless(world)
	if err != nil {
		return nil, err
	}
	now := e.Sec()
	server := Get(r, 1061)
	expiry := e.Config.Constants.N("SAGE_BLESS_TIME") * 1000
	save := func(out any) (any, error) { return out, writePrivate(world, "sage:bless", v) }
	if op == "getBlessData" {
		list := []any{}
		ids := []int64{}
		for id, b := range v.Entries {
			if b.Server == server && id+expiry > now*1000 && !b.Claims[r.ID] && id > Get(r, 3065) {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			list = append(list, sageBlessInfo(v.Entries[id]))
		}
		return map[string]any{"blessDataList": list}, nil
	}
	if op == "sendBless" {
		if Get(r, Key(2004, 941)) == 0 {
			return nil, Deny("sage blessing locked")
		}
		desc = strings.TrimSpace(desc)
		if utf8.RuneCountInString(desc) > 100 || strings.ContainsAny(desc, "\x00\r\n") {
			return nil, Deny("invalid sage blessing text")
		}
		titles := []int64{}
		for _, row := range e.Config.Tables["LeaderTitle"] {
			if row.N("type") != 0 && Get(r, Key(12003, row.N("tid"))) > now {
				titles = append(titles, row.N("tid"))
			}
		}
		if len(titles) == 0 {
			return nil, Deny("active sage title required")
		}
		day := (now + 28800) / 86400
		count := Get(r, 1065)
		if (Get(r, 2065)+28800)/86400 != day {
			count = 0
		}
		if count >= e.Config.Constants.N("SAGE_BLESS_LIMIT") {
			return nil, Deny("sage blessing daily limit")
		}
		id = max(now*1000, v.Last+1)
		v.Last = id
		sort.Slice(titles, func(i, j int) bool { return titles[i] < titles[j] })
		b := &SageBlessEntry{ID: id, Role: r.ID, Server: server, Desc: desc, Titles: titles, Likes: map[int64]bool{}, Claims: map[int64]bool{}}
		v.Entries[id] = b
		r.Set(1065, count+1)
		r.Set(2065, now)
		r.Set(5065, id)
		return save(sageBlessInfo(b))
	}
	if op == "settleBless" {
		list := []any{}
		ids := []int64{}
		for id, b := range v.Entries {
			if b.Role == r.ID && b.Server == server && !b.Settled && id+expiry <= now*1000 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		award := NewAward()
		for _, id := range ids {
			b := v.Entries[id]
			n := int64(len(b.Likes)) * e.Config.Constants.N("SAGE_BLESS_RATE")
			if n > 0 {
				if err = e.Grant(r, award, 101000, n); err != nil {
					return nil, err
				}
			}
			players := []int64{}
			for pid := range b.Likes {
				players = append(players, pid)
			}
			sort.Slice(players, func(i, j int) bool { return players[i] < players[j] })
			list = append(list, map[string]any{"blessId": id, "roleId": b.Role, "likeCount": len(b.Likes), "likeRoleIdList": players, "totalBlessCount": b.Total})
			b.Settled = true
		}
		if len(list) > 0 {
			r.Set(9065, now)
		}
		return save(list)
	}
	b := v.Entries[id]
	if b == nil || b.Server != server {
		return nil, Deny("sage blessing unavailable")
	}
	if op == "getLikeCount" {
		return int64(len(b.Likes)), nil
	}
	if id+expiry <= now*1000 {
		return nil, Deny("sage blessing expired")
	}
	if op == "likeBless" {
		if b.Likes[r.ID] {
			return nil, Deny("sage blessing already liked")
		}
		if Get(r, Key(2004, 941)) == 0 {
			return nil, Deny("sage blessing locked")
		}
		b.Likes[r.ID] = true
		r.Set(7065, Get(r, 7065)+1)
		r.Set(8065, id)
		return save(map[string]any{})
	}
	if op != "gainBless" {
		return nil, Deny("unknown sage blessing operation")
	}
	if b.Claims[r.ID] || id <= Get(r, 3065) {
		return nil, Deny("sage blessing already handled")
	}
	if !skip && Get(r, Key(2004, 941)) == 0 {
		return nil, Deny("sage blessing locked")
	}
	award := NewAward()
	day := (now + 28800) / 86400
	if state(r)["sage:bless-receive-day"] != day {
		state(r)["sage:bless-receive-day"] = day
		r.Set(4065, 0)
	}
	if !skip {
		n := min(int64(10), max(int64(0), e.Config.Constants.N("SAGE_BLESS_DIAMOND_LIMIT")-Get(r, 4065)))
		if n > 0 {
			if err = e.Grant(r, award, 101000, n); err != nil {
				return nil, err
			}
			r.Set(4065, Get(r, 4065)+n)
			b.Total += n
		}
	}
	b.Claims[r.ID] = true
	r.Set(3065, max(Get(r, 3065), id))
	return save(award)
}
