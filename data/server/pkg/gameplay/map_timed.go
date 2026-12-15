package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local compatibility: one available event per pack, stable table order, no
// replacement of unfinished events, and no retroactive triggering of old slots.
func (e *Engine) TriggerTime(r *storage.Role, id int64) error {
	row := e.Config.Get("EventTriggerTime", id)
	if row == nil || Get(r, Key(2004, 51)) == 0 {
		return Deny("timed events locked")
	}
	now := e.Sec()
	day := (now + 28800) / 86400
	second := (now + 28800) % 86400
	if second < row.N("time") || second >= row.N("time")+7200 {
		return Deny("event trigger outside time slot")
	}
	stamp := day*86400 - 28800 + row.N("time")
	if Get(r, Key(20010, id)) >= stamp {
		return nil
	}
	occupied := map[int64]bool{}
	for _, ev := range e.Config.Tables["MapEvent"] {
		tid := ev.N("tid")
		status := Get(r, Key(6010, tid))
		if status > 0 && status < 4 {
			occupied[Get(r, Key(21010, tid))] = true
		}
	}
	count := 0
	for _, raw := range row.A("event_pack") {
		pack := e.Config.Get("EventPack", gameconfig.Number(raw))
		if pack == nil {
			return Deny("unknown event pack")
		}
		if mod := pack.N("mod"); mod > 0 && Get(r, Key(2004, mod)) == 0 {
			continue
		}
		active := false
		for _, raw := range pack.A("event_list") {
			s := Get(r, Key(6010, gameconfig.Number(raw)))
			if s > 0 && s < 4 {
				active = true
				break
			}
		}
		if active {
			continue
		}
		for _, raw := range pack.A("event_list") {
			tid := gameconfig.Number(raw)
			ev := e.Config.Get("MapEvent", tid)
			if ev == nil {
				return Deny("unknown timed event")
			}
			if ev.N("type") != 1 && e.Config.Get("ChooseEvent", tid) == nil && e.Config.Get("AppointEvent", tid) == nil {
				continue
			}
			var pos int64
			for _, p := range ev.A("posList") {
				if n := gameconfig.Number(p); !occupied[n] {
					pos = n
					break
				}
			}
			if pos == 0 {
				continue
			}
			occupied[pos] = true
			r.Set(Key(6010, tid), 1)
			r.Set(Key(21010, tid), pos)
			r.Set(Key(23010, tid), 0)
			r.Set(Key(17010, tid), 0)
			delete(state(r), fmt.Sprintf("map:choice:%d", tid))
			count++
			break
		}
	}
	if count == 0 {
		return Deny("no supported available event in this slot")
	}
	r.Set(Key(20010, id), stamp)
	r.Set(15010, now)
	return nil
}

func (e *Engine) StartMapAppoint(r *storage.Role, id int64, giants []int64) error {
	row := e.Config.Get("AppointEvent", id)
	if row == nil || Get(r, Key(6010, id)) != 1 || len(giants) == 0 || int64(len(giants)) > row.N("giant_count") {
		return Deny("invalid event appointment")
	}
	seen := map[int64]bool{}
	for _, g := range giants {
		if seen[g] || e.Config.Get("Giant", g) == nil || Get(r, Key(1022, g)) == 0 {
			return Deny("invalid appointed giant")
		}
		seen[g] = true
		if other := Get(r, Key(16010, g)); other > 0 && Get(r, Key(6010, other)) != 4 {
			return Deny("giant already appointed")
		}
	}
	fit := int64(0)
	needs, params, values := row.A("needs"), row.A("params"), row.A("values")
	if len(needs) != len(params) || len(needs) != len(values) {
		return Deny("invalid appointment conditions")
	}
	for i, raw := range needs {
		kind, param := gameconfig.Number(raw), gameconfig.Number(params[i])
		n := int64(0)
		for _, id := range giants {
			g := e.Config.Get("Giant", id)
			ok := false
			switch kind {
			case 1:
				ok = true
			case 2:
				ok = g.N("age") == param
			case 3:
				ok = g.N("soldier_type") == param
			case 4:
				ok = e.giantEffect(r, id).N("quality") >= param
			case 5:
				for _, v := range g.A("school_trends") {
					if gameconfig.Number(v) == param {
						ok = true
					}
				}
			default:
				return Deny("unsupported appointment condition")
			}
			if ok {
				n++
			}
		}
		if n >= gameconfig.Number(values[i]) {
			fit++
		}
	}
	quality := int64(0)
	if fit == int64(len(needs)) {
		quality = 2
	} else if fit > 0 {
		quality = 1
	}
	state(r)[fmt.Sprintf("map:appoint-quality:%d", id)] = quality
	for _, g := range giants {
		r.Set(Key(16010, g), id)
	}
	r.Set(Key(17010, id), e.Sec()+e.Config.Constants.N("EVENT_APPOINT_TIME"))
	r.Set(Key(6010, id), 2)
	return nil
}

func (e *Engine) SettleMapAppoints(r *storage.Role) {
	for _, row := range e.Config.Tables["AppointEvent"] {
		id := row.N("tid")
		if Get(r, Key(6010, id)) == 2 && Get(r, Key(17010, id)) > 0 && Get(r, Key(17010, id)) <= e.Sec() {
			r.Set(Key(6010, id), 3)
		}
	}
}

func (e *Engine) CommitMapAppoint(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("AppointEvent", id)
	end := Get(r, Key(17010, id))
	status := Get(r, Key(6010, id))
	if row == nil || end <= 0 || end > e.Sec() || (status != 2 && status != 3) || Get(r, Key(23010, id)) != 0 {
		return nil, Deny("appointment not ready or already claimed")
	}
	quality := state(r)[fmt.Sprintf("map:appoint-quality:%d", id)]
	if quality < 0 || quality > 2 {
		return nil, Deny("invalid appointment result")
	}
	prefix := []string{"base", "better", "best"}[quality]
	items, counts := row.A(prefix+"_award"), row.A(prefix+"_count")
	if len(items) != len(counts) {
		return nil, Deny("invalid appointment rewards")
	}
	award := NewAward()
	for i, v := range items {
		if err := e.Grant(r, award, gameconfig.Number(v), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	r.Set(Key(6010, id), 4)
	r.Set(Key(23010, id), 1)
	for _, g := range e.Config.Tables["Giant"] {
		gid := g.N("tid")
		if Get(r, Key(16010, gid)) == id {
			r.Set(Key(16010, gid), 0)
		}
	}
	return award, nil
}
