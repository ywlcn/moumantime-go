package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func WarIntelParticipants(shared *storage.Role) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, g := range u.Guilds {
		for _, m := range g.Members {
			set[m.Account] = true
		}
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) warIntelTeam(r *storage.Role, kind int64) (map[string]any, error) {
	stats, err := e.WarSoldierProjection(r, kind, Get(r, Key(90041, kind)))
	if err != nil {
		return nil, err
	}
	best, power := int64(0), int64(-1)
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if g.N("soldier_type") == kind && Get(r, Key(1022, id)) > 0 {
			n := Get(r, Key(52099, id))
			if n > power || (n == power && id < best) {
				best, power = id, n
			}
		}
	}
	skin := int64(0)
	if best != 0 {
		giant, er := e.combatGiant(r, best, 1)
		if er != nil {
			return nil, er
		}
		skin = giant.Skin
	}
	return map[string]any{"playerId": r.ID, "soldierType": kind, "teamPower": stats.Power, "giantSkin": skin, "soldierCount": stats.Count}, nil
}

func (e *Engine) WarIntelCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	if u.ForRole(actor.ID) == nil {
		return nil, Deny("actual union membership required")
	}
	if err = e.WarUnionQualification(u.ForRole(actor.ID)); err != nil {
		return nil, err
	}
	city, union := args.N("tid"), args.N("unionId")
	if op == "getDefenders" || op == "getAttackers" {
		if e.Config.Get("WarCity", city) == nil {
			return nil, Deny("unknown war city")
		}
	}
	if op != "getDefenders" && u.Guilds[union] == nil {
		return nil, Deny("unknown actual union")
	}
	residents, stationed, defenders, queue := []any{}, []any{}, []any{}, []any{}
	for gid, g := range u.Guilds {
		for _, member := range g.Members {
			r := roles[member.Account]
			if r == nil || r.ID != member.ID {
				return nil, ErrUnionParticipants
			}
			if err = e.WarMovementSync(r); err != nil {
				return nil, err
			}
			all, er := readPrivate[map[int64]*WarMovement](r, "war:movement")
			if er != nil {
				return nil, er
			}
			if Get(r, 21041) == city {
				residents = append(residents, r.ID)
			}
			if op == "getAttackers" && gid == union {
				attacks, er := readWarAssaults(r)
				if er != nil {
					return nil, er
				}
				for kind, a := range attacks {
					if !a.Finished && a.City == city && a.UnionID == gid && Get(r, Key(89041, kind)) == 1 {
						v, er := e.warIntelTeam(r, kind)
						if er != nil {
							return nil, er
						}
						queue = append(queue, v)
					}
				}
			}
			for kind, m := range all {
				if m == nil || m.UnionID != gid || Get(r, Key(89041, kind)) != m.State || Get(r, Key(90041, kind)) <= 0 {
					continue
				}
				if m.State != 1 && m.State != 6 && m.State != 8 {
					continue
				}
				if op == "getUnionTeamInfo" {
					if gid == union && (m.State == 6 || m.State == 8) {
						v, er := e.warIntelTeam(r, kind)
						if er != nil {
							return nil, er
						}
						stationed = append(stationed, v)
					}
					continue
				}
				if m.Target != city {
					continue
				}
				v, er := e.warIntelTeam(r, kind)
				if er != nil {
					return nil, er
				}
				switch m.State {
				case 1:
					// Defend movement is not an assault queue. Dispatch will supply attack records.
				case 6:
					defenders = append(defenders, v)
				case 8:
					stationed = append(stationed, v)
				}
			}
		}
	}
	sort.Slice(residents, func(i, j int) bool { return residents[i].(int64) < residents[j].(int64) })
	sortTeams := func(list []any) {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i].(map[string]any), list[j].(map[string]any)
			if a["playerId"] != b["playerId"] {
				return a["playerId"].(int64) < b["playerId"].(int64)
			}
			return a["soldierType"].(int64) < b["soldierType"].(int64)
		})
	}
	sortTeams(stationed)
	sortTeams(defenders)
	sortTeams(queue)
	switch op {
	case "getUnionTeamInfo":
		return map[string]any{"teamList": stationed}, nil
	case "getAttackers":
		return map[string]any{"queue": queue}, nil
	case "getDefenders":
		row := e.Config.Get("WarCity", city)
		ids, counts := row.A("npc_list"), row.A("npc_count")
		if Get(actor, 62041) != 0 {
			ids, counts = row.A("mess_npc_list"), row.A("mess_npc_count")
		}
		if len(ids) != len(counts) {
			return nil, Deny("invalid configured city defenders")
		}
		npcs := []any{}
		for i, id := range ids {
			tid, n := gameconfig.Number(id), gameconfig.Number(counts[i])
			territory, er := readWarTerritory(shared)
			if er != nil {
				return nil, er
			}
			if c := territory.Cities[city]; c != nil && c.Round == Get(actor, 63041) {
				n = c.NPC[tid]
			}
			if e.Config.Get("WarSoldierNpc", tid) == nil || n < 0 {
				return nil, Deny("invalid configured city NPC")
			}
			if n > 0 {
				npcs = append(npcs, map[string]any{"npcTid": tid, "count": n})
			}
		}
		return map[string]any{"roleIdList": residents, "npcList": npcs, "teamList": stationed, "defendList": defenders}, nil
	}
	return nil, Deny("unknown war inspection")
}
