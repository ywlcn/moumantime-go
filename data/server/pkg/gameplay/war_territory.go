package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func WarTerritoryOwners(shared *storage.Role, round int64) (map[int64]int64, error) {
	v, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	for id, c := range v.Cities {
		if c.Round == round {
			out[id] = c.Owner
		}
	}
	return out, nil
}

func (e *Engine) WarTerritoryProject(shared, r *storage.Role, roles map[string]*storage.Role) ([]any, []any, error) {
	if err := e.WarWorldClockSync(shared, roles); err != nil {
		return nil, nil, err
	}
	for account, p := range roles {
		if account != shared.Account {
			if err := e.WarFoundationSync(p); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := e.WarCapitalSync(shared, roles); err != nil {
		return nil, nil, err
	}
	if err := e.WarHomeSync(shared, roles); err != nil {
		return nil, nil, err
	}
	if err := e.WarOrdersSync(shared, roles); err != nil {
		return nil, nil, err
	}
	if err := e.WarRankSettlementSync(shared, roles); err != nil {
		return nil, nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return nil, nil, Deny("actual union membership required")
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return nil, nil, err
	}
	owners, err := WarTerritoryOwners(shared, Get(r, 63041))
	if err != nil {
		return nil, nil, err
	}
	people := map[int64]int64{}
	for _, member := range g.Members {
		p := roles[member.Account]
		if p == nil {
			return nil, nil, ErrUnionParticipants
		}
		home, capital := Get(p, 21041), Get(p, 25041)
		people[home]++
		if owners[home] == 0 {
			owners[home] = g.ID
		}
		if owners[capital] == 0 {
			owners[capital] = g.ID
		}
	}
	camps, counts := []any{}, []any{}
	owned := int64(0)
	for _, row := range e.Config.Tables["WarCity"] {
		if row.N("map") != Get(r, 71041) {
			camps = append(camps, map[string]any{"cityTid": row.N("tid"), "unionId": int64(0)})
			continue
		}
		city := row.N("tid")
		owner := owners[city]
		if owner == g.ID {
			owned++
		}
		camps = append(camps, map[string]any{"cityTid": city, "unionId": owner})
		nums := row.A("npc_count")
		if Get(r, 62041) != 0 {
			nums = row.A("mess_npc_count")
		}
		maxCount := int64(0)
		for _, n := range nums {
			maxCount += gameconfig.Number(n)
		}
		left := maxCount
		if c := world.Cities[city]; c != nil && c.Round == Get(r, 63041) {
			left = 0
			for _, n := range c.NPC {
				left += n
			}
		}
		counts = append(counts, map[string]any{"cityTid": city, "npcCount": left, "npcMax": maxCount, "peopleCount": people[city]})
	}
	for _, member := range g.Members {
		roles[member.Account].Set(Key(82041, g.ID), owned)
		if err = e.WarCityProductionSync(shared, roles[member.Account], owners); err != nil {
			return nil, nil, err
		}
	}
	sort.Slice(camps, func(i, j int) bool {
		return camps[i].(map[string]any)["cityTid"].(int64) < camps[j].(map[string]any)["cityTid"].(int64)
	})
	return camps, counts, nil
}

func (e *Engine) WarAssaultRecall(shared, r *storage.Role, roles map[string]*storage.Role, kind int64) (any, bool, error) {
	all, err := readWarAssaults(r)
	if err != nil {
		return nil, false, err
	}
	a := all[kind]
	if a == nil || a.Finished {
		return nil, false, nil
	}
	if state := Get(r, Key(89041, kind)); state != 1 && state != 4 {
		return nil, true, Deny("fighting siege team cannot recall")
	}
	m := &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 6, Start: a.Path[0], Target: a.City, Path: append([]int64{}, a.Path...)}
	if Get(r, Key(89041, kind)) == 1 {
		m.State = 1
		m.Begin = a.Start
		m.End = a.End
	}
	e.returnWarMovement(r, m)
	moves, err := e.warMovementSync(r)
	if err != nil {
		return nil, true, err
	}
	moves[kind] = m
	r.Set(Key(89041, kind), m.State)
	a.Finished = true
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, true, err
	}
	if err = writePrivate(r, "war:assault", all); err != nil {
		return nil, true, err
	}
	if a.Kills > 0 {
		u, er := ReadUnions(shared)
		if er != nil {
			return nil, true, er
		}
		g := u.ForRole(r.ID)
		if g != nil && g.ID == a.UnionID {
			if er = e.RecordUnionHonor(shared, roles, siegeHonorKey(a.ID), g.ID, a.Kills, 0); er != nil {
				return nil, true, er
			}
		}
	}
	return warMovementView(r, m), true, nil
}
