package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type UnionAid struct {
	OwnerID, Type, Tid, Start, End, Count, Time, MaxCount int64
	Level                                                 int64
	Helpers                                               map[int64]bool
}

type aidSchema struct {
	table                                string
	tid, start, end, flag, list, reduced int64
}

var unionAidSchemas = []aidSchema{
	{"Tech", 3012, 4012, 5012, 24051, 10012, 12012},
	{"Mastery", 2107, 4107, 5107, 25051, 11012, 13012},
	{"Craft", 1311, 3311, 4311, 49051, 18012, 19012},
}

func (e *Engine) aidLimits(r *storage.Role) (count, seconds int64, err error) {
	count = e.Config.Constants.N("AID_INIT_COUNT")
	seconds = e.Config.Constants.N("AID_INIT_TIME")
	err = e.wallEffects(r, func(effect, arg, value int64) error {
		if e.Config.Get("Effect", effect).N("prop") == 1001 {
			if arg == 41 {
				count += value
			}
			if arg == 42 {
				seconds += value * 60
			}
		}
		return nil
	})
	return
}

func (e *Engine) pruneUnionAid(g *UnionData, roles map[string]*storage.Role) {
	for key, a := range g.AidRequests {
		member, exists := g.Members[a.OwnerID]
		r := roles[member.Account]
		if !exists || r == nil || a.Type < 0 || a.Type >= int64(len(unionAidSchemas)) {
			delete(g.AidRequests, key)
			continue
		}
		s := unionAidSchemas[a.Type]
		if Get(r, s.tid) != a.Tid || Get(r, s.start) != a.Start || Get(r, s.end) <= e.Sec() || researchAidLevel(r, a.Type, a.Tid) != a.Level {
			delete(g.AidRequests, key)
			continue
		}
		a.End = Get(r, s.end)
	}
}

func (e *Engine) projectUnionAid(r *storage.Role, g *UnionData) {
	r.Set(23051, 0)
	for _, s := range unionAidSchemas {
		r.Set(s.flag, false)
	}
	if g == nil {
		return
	}
	var waiting int64
	for _, a := range g.AidRequests {
		if a.End <= e.Sec() || a.Type < 0 || a.Type >= int64(len(unionAidSchemas)) {
			continue
		}
		if a.OwnerID == r.ID {
			r.Set(unionAidSchemas[a.Type].flag, true)
		} else if !a.Helpers[r.ID] && a.Count < a.MaxCount {
			waiting++
		}
	}
	r.Set(23051, waiting)
}

func (e *Engine) unionAidCommand(g *UnionData, roles map[string]*storage.Role, r *storage.Role, op string, args map[string]any) (any, error) {
	if op == "unionAid" {
		typ := gameconfig.Number(args["type"])
		if _, exists := args["type"]; !exists || typ < 0 || typ >= int64(len(unionAidSchemas)) {
			return nil, Deny("invalid aid type")
		}
		s := unionAidSchemas[typ]
		tid := Get(r, s.tid)
		if e.Config.Get(s.table, tid) == nil || Get(r, s.end) <= e.Sec() {
			return nil, Deny("no active research to help")
		}
		key := fmt.Sprintf("%d:%d", r.ID, typ)
		if g.AidRequests[key] != nil {
			return nil, Deny("aid already requested")
		}
		count, _, err := e.aidLimits(r)
		if err != nil {
			return nil, err
		}
		if g.AidRequests == nil {
			g.AidRequests = map[string]*UnionAid{}
		}
		helpers := map[int64]bool{}
		for raw := range r.Attributes {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err == nil && id >= 100000 && id%100000 == s.list && Get(r, id) != 0 {
				helpers[id/100000] = true
			}
		}
		if int64(len(helpers)) >= count {
			return nil, Deny("research help limit reached")
		}
		g.AidRequests[key] = &UnionAid{OwnerID: r.ID, Type: typ, Tid: tid, Level: researchAidLevel(r, typ, tid), Start: Get(r, s.start), End: Get(r, s.end), Count: int64(len(helpers)), Time: Get(r, s.reduced), MaxCount: count, Helpers: helpers}
		return map[string]any{}, nil
	}
	if op == "aidOthers" {
		var helped int64
		for _, a := range g.AidRequests {
			if a.OwnerID == r.ID || a.Helpers[r.ID] || a.Count >= a.MaxCount || a.End <= e.Sec() {
				continue
			}
			owner := roles[g.Members[a.OwnerID].Account]
			if owner == nil {
				return nil, ErrUnionParticipants
			}
			_, seconds, err := e.aidLimits(owner)
			if err != nil {
				return nil, err
			}
			seconds = min(seconds, a.End-e.Sec())
			if seconds <= 0 {
				continue
			}
			s := unionAidSchemas[a.Type]
			a.End -= seconds
			a.Time += seconds
			a.Count++
			a.Helpers[r.ID] = true
			owner.Set(s.end, a.End)
			owner.Set(s.reduced, a.Time)
			owner.Set(Key(s.list, r.ID), true)
			helped++
		}
		if helped == 0 {
			return nil, Deny("no eligible alliance help")
		}
		return map[string]any{}, nil
	}
	list := []map[string]any{}
	for _, a := range g.AidRequests {
		row := map[string]any{"ownerId": a.OwnerID, "tid": int64(0), "masteryTid": int64(0), "craftTid": int64(0), "count": a.Count, "time": a.Time, "maxCount": a.MaxCount}
		row[[]string{"tid", "masteryTid", "craftTid"}[a.Type]] = a.Tid
		list = append(list, row)
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["ownerId"].(int64) < list[j]["ownerId"].(int64) })
	return list, nil
}

func researchAidLevel(r *storage.Role, typ, tid int64) int64 {
	if typ == 1 {
		return Get(r, Key(3107, tid))
	}
	if typ == 2 {
		return Get(r, Key(2311, tid))
	}
	return 0
}

func clearResearchAid(r *storage.Role, list, reduced int64) {
	for raw := range r.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id >= 100000 && id%100000 == list {
			r.Set(id, 0)
		}
	}
	r.Set(reduced, 0)
}
