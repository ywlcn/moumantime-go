package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type warCapitalMove struct {
	Round, From, To, End, Actor, Leader int64
	Back, Cache                         bool
}

func warCapitalFields(r *storage.Role, m *warCapitalMove) {
	if m == nil {
		r.Set(26041, 0)
		r.Set(27041, 0)
		r.Set(28041, false)
		r.Set(29041, 0)
		return
	}
	r.Set(26041, m.To)
	r.Set(27041, m.End)
	r.Set(28041, m.Back)
	r.Set(29041, m.Actor)
}
func WarCapitalViews(shared *storage.Role) []any {
	moves, err := readPrivate[map[int64]*warCapitalMove](shared, "war:capital:v1")
	out := []any{}
	if err != nil {
		return out
	}
	for _, m := range moves {
		if m != nil {
			out = append(out, map[string]any{"playerId": m.Leader, "capital": true, "from": m.From, "to": m.To, "arriveTime": m.End, "back": m.Back})
		}
	}
	return out
}
func (e *Engine) WarCapitalSync(shared *storage.Role, roles map[string]*storage.Role) error {
	moves, err := readPrivate[map[int64]*warCapitalMove](shared, "war:capital:v1")
	if err != nil {
		return err
	}
	for _, r := range roles {
		if Get(r, 27041) > 0 {
			warCapitalFields(r, nil)
		}
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	positions, err := readPrivate[map[int64]struct{ Round, City int64 }](shared, "war:capital-positions:v1")
	if err != nil {
		return err
	}
	if positions == nil {
		positions = map[int64]struct{ Round, City int64 }{}
	}
	for id, pos := range positions {
		g := u.Guilds[id]
		if g == nil {
			delete(positions, id)
			continue
		}
		for _, member := range g.Members {
			p := roles[member.Account]
			if p == nil {
				return ErrUnionParticipants
			}
			if Get(p, 63041) == pos.Round && Get(p, 71041) == e.Config.Get("WarCity", pos.City).N("map") {
				p.Set(25041, pos.City)
			}
		}
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	for id, m := range moves {
		if m == nil {
			continue
		}
		g := u.Guilds[id]
		if g == nil {
			delete(moves, id)
			continue
		}
		leader, ok := g.Members[g.Leader]
		if !ok {
			delete(moves, id)
			continue
		}
		r := roles[leader.Account]
		if r == nil {
			return ErrUnionParticipants
		}
		valid := m.Round == Get(r, 63041) && e.Config.Get("WarCity", m.To).N("map") == Get(r, 71041)
		complete := e.Sec() >= m.End
		owns := false
		if c := w.Cities[m.To]; c != nil && c.Round == m.Round {
			owns = c.Owner == id
			if m.Cache && c.Owner == 0 {
				owns = true
			}
		} else if m.Cache {
			owns = true
		}
		for _, member := range g.Members {
			p := roles[member.Account]
			if p == nil || p.ID != member.ID {
				return ErrUnionParticipants
			}
			if !valid || complete {
				if valid && complete && !m.Back && owns {
					p.Set(25041, m.To)
					positions[id] = struct{ Round, City int64 }{m.Round, m.To}
				}
				warCapitalFields(p, nil)
			} else {
				warCapitalFields(p, m)
			}
		}
		if !valid || complete {
			delete(moves, id)
		}
	}
	if err = writePrivate(shared, "war:capital-positions:v1", positions); err != nil {
		return err
	}
	return writePrivate(shared, "war:capital:v1", moves)
}
func (e *Engine) WarCapital(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	if g.WarCommand == nil || !g.WarCommand.Commanders[actor.ID] {
		return nil, Deny("actual commander required")
	}
	if err = e.WarCapitalSync(shared, roles); err != nil {
		return nil, err
	}
	moves, err := readPrivate[map[int64]*warCapitalMove](shared, "war:capital:v1")
	if err != nil {
		return nil, err
	}
	if moves == nil {
		moves = map[int64]*warCapitalMove{}
	}
	m := moves[g.ID]
	if op == "cancelMoveCapital" {
		if m == nil || m.Back {
			return nil, Deny("no outbound capital move")
		}
		duration := e.Config.Constants.N("WAR_BACK_DURATION")
		if duration <= 0 {
			return nil, Deny("capital return duration missing")
		}
		m.From, m.To = m.To, m.From
		m.End = e.Sec() + duration
		m.Back = true
	} else if op == "moveCapital" {
		if m != nil {
			return nil, Deny("capital already moving")
		}
		if Get(actor, 16042) != 12 || Get(actor, 48041) > e.Sec() {
			return nil, Deny("capital move unavailable")
		}
		target := args.N("tid")
		city := e.Config.Get("WarCity", target)
		if city == nil || city.N("map") != Get(actor, 71041) || target == Get(actor, 25041) {
			return nil, Deny("invalid capital destination")
		}
		owners, er := WarTerritoryOwners(shared, Get(actor, 63041))
		if er != nil {
			return nil, er
		}
		owned := int64(0)
		for _, id := range owners {
			if id == g.ID {
				owned++
			}
		}
		cache := owned == 0
		if cache {
			if city.N("lv") > e.Config.Constants.N("WAR_MOVE_CACHE_CAPITAL_LV_LIMIT") || owners[target] != 0 {
				return nil, Deny("invalid temporary camp")
			}
			count := int64(0)
			for id, other := range u.Guilds {
				if id == g.ID {
					continue
				}
				leader, ok := other.Members[other.Leader]
				if !ok {
					continue
				}
				r := roles[leader.Account]
				if r == nil {
					return nil, ErrUnionParticipants
				}
				if Get(r, 71041) != Get(actor, 71041) || Get(r, 63041) != Get(actor, 63041) {
					continue
				}
				planned := moves[id]
				if Get(r, 25041) == target || (planned != nil && planned.To == target) {
					count++
				}
			}
			if count >= e.Config.Constants.N("WAR_CACHE_UNION_LIMIT") {
				return nil, Deny("temporary camp capacity")
			}
		} else if owners[target] != g.ID {
			return nil, Deny("guild does not own destination")
		}
		for _, r := range roles {
			attacks, er := readWarAssaults(r)
			if er != nil {
				return nil, er
			}
			for _, a := range attacks {
				if !a.Finished && a.Round == Get(actor, 63041) && (a.City == target || a.City == Get(actor, 25041)) {
					return nil, Deny("capital or destination under siege")
				}
			}
		}
		duration := e.Config.Constants.N("WAR_MOVE_CAPITAL_DURATION")
		if cache {
			duration = e.Config.Constants.N("WAR_MOVE_CACHE_CAPITAL_DURATION")
		}
		if duration <= 0 {
			return nil, Deny("capital duration missing")
		}
		m = &warCapitalMove{Round: Get(actor, 63041), From: Get(actor, 25041), To: target, End: e.Sec() + duration, Actor: actor.ID, Leader: g.Leader, Cache: cache}
		moves[g.ID] = m
	} else {
		return nil, Deny("unknown capital operation")
	}
	for _, member := range g.Members {
		r := roles[member.Account]
		if r == nil || r.ID != member.ID {
			return nil, ErrUnionParticipants
		}
		warCapitalFields(r, m)
	}
	return true, writePrivate(shared, "war:capital:v1", moves)
}
