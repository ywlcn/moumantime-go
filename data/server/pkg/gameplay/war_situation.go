package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local intelligence is derived from durable current-round forces. No random alerts.
func (e *Engine) WarSituationCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if op != "getSituation" || Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war situation unavailable")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if err = e.WarUnionQualification(own); err != nil {
		return nil, err
	}
	round, worldMap := Get(actor, 63041), Get(actor, 71041)
	owners, err := WarTerritoryOwners(shared, round)
	if err != nil {
		return nil, err
	}
	valid := func(id int64) bool { r := e.Config.Get("WarCity", id); return r != nil && r.N("map") == worldMap }
	homes := map[int64]bool{}
	if valid(Get(actor, 25041)) {
		homes[Get(actor, 25041)] = true
	}
	for city, gid := range owners {
		if gid == own.ID && valid(city) {
			homes[city] = true
		}
	}
	adjacent := map[int64]int64{}
	for city := range homes {
		for _, n := range e.Config.Get("WarCity", city).A("near") {
			id := gameconfig.Number(n)
			if valid(id) && (adjacent[id] == 0 || city < adjacent[id]) {
				adjacent[id] = city
			}
		}
	}
	guards := map[int64]int64{}
	type tip struct{ Type, City, Union int64 }
	tips := map[tip]bool{}
	for gid, g := range u.Guilds {
		for _, mem := range g.Members {
			r := roles[mem.Account]
			if r == nil || r.ID != mem.ID {
				return nil, ErrUnionParticipants
			}
			if Get(r, 63041) != round || Get(r, 71041) != worldMap || Get(r, Key(2004, 5006)) == 0 {
				continue
			}
			moves, er := e.warMovementSync(r)
			if er != nil {
				return nil, er
			}
			for kind, m := range moves {
				if m == nil || m.Round != round || m.UnionID != gid || Get(r, Key(90041, kind)) <= 0 || Get(r, Key(89041, kind)) != m.State {
					continue
				}
				if (m.State == 6 || m.State == 8) && valid(m.Target) {
					guards[m.Target]++
					if gid != own.ID && adjacent[m.Target] > 0 {
						tips[tip{3, adjacent[m.Target], gid}] = true
					}
				}
			}
			attacks, er := readWarAssaults(r)
			if er != nil {
				return nil, er
			}
			for kind, a := range attacks {
				if a != nil && !a.Finished && a.Round == round && a.UnionID == gid && gid != own.ID && a.End > e.Sec() && Get(r, Key(89041, kind)) == 1 && Get(r, Key(90041, kind)) > 0 && adjacent[a.City] > 0 {
					tips[tip{2, a.City, gid}] = true
				}
			}
		}
	}
	// Owned enemy cities with no surviving stationed teams are genuinely unguarded.
	// Neutral weakness needs an original threshold; do not invent neutral empty cities.
	for city, gid := range owners {
		if gid != 0 && gid != own.ID && adjacent[city] > 0 && guards[city] == 0 && valid(city) {
			tips[tip{1, city, gid}] = true
		}
	}
	ordered := []tip{}
	for t := range tips {
		ordered = append(ordered, t)
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.Type != b.Type {
			return a.Type > b.Type
		}
		if a.City != b.City {
			return a.City < b.City
		}
		return a.Union < b.Union
	})
	out := []any{}
	for _, t := range ordered {
		out = append(out, map[string]any{"type": t.Type, "city": t.City, "unionId": t.Union})
	}
	return map[string]any{"tipOffList": out}, nil
}
