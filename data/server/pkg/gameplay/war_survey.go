package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local world policy: report only qualified, actually joined guilds in this map.
// Spy rows exclude the requesting guild; camp rows include it when still unlanded.
func (e *Engine) WarSurveyCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := unions.ForRole(actor.ID)
	if err = e.WarUnionQualification(own); err != nil {
		return nil, err
	}
	if op != "getCacheUnionList" && op != "getSpyInfo" {
		return nil, Deny("unknown war survey")
	}
	if op == "getCacheUnionList" {
		city := e.Config.Get("WarCity", args.N("tid"))
		if city == nil || city.N("map") != Get(actor, 71041) {
			return nil, Deny("unknown current war city")
		}
	}
	owners, err := WarTerritoryOwners(shared, Get(actor, 63041))
	if err != nil {
		return nil, err
	}
	counts := map[int64]int64{}
	for city, gid := range owners {
		if gid > 0 && e.Config.Get("WarCity", city).N("map") == Get(actor, 71041) {
			counts[gid]++
		}
	}
	ids := []int64{}
	for id := range unions.Guilds {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	camps, info := []any{}, []any{}
	for _, id := range ids {
		g := unions.Guilds[id]
		if e.WarUnionQualification(g) != nil {
			continue
		}
		member, exists := g.Members[g.Leader]
		if !exists {
			continue
		}
		r := roles[member.Account]
		if r == nil || r.ID != member.ID {
			return nil, ErrUnionParticipants
		}
		if Get(r, Key(2004, 5006)) == 0 || Get(r, 71041) != Get(actor, 71041) || Get(r, 63041) != Get(actor, 63041) {
			continue
		}
		capital := Get(r, 25041)
		city := e.Config.Get("WarCity", capital)
		if city == nil || city.N("map") != Get(actor, 71041) {
			return nil, Deny("invalid persisted guild capital")
		}
		if id != own.ID {
			info = append(info, map[string]any{"unionId": id, "capital": capital, "count": counts[id]})
		}
		if counts[id] == 0 && capital == args.N("tid") {
			camps = append(camps, id)
		}
	}
	if op == "getCacheUnionList" {
		return map[string]any{"unionIdList": camps}, nil
	}
	return map[string]any{"infoList": info}, nil
}
