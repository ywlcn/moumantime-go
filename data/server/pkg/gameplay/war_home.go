package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type warHomeMove struct {
	Union, Round, From, To, End int64
	Back                        bool
}

func warSetHome(r *storage.Role, city int64) error {
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return err
	}
	for kind, m := range moves {
		if m != nil && m.State == 8 && Get(r, Key(89041, kind)) == 8 {
			m.Start = city
			m.Target = city
			m.Path = []int64{}
			m.Begin = 0
			m.End = 0
		}
	}
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return err
	}
	r.Set(21041, city)
	return nil
}

func warHomeFields(r *storage.Role, m *warHomeMove) {
	if m == nil {
		r.Set(22041, 0)
		r.Set(23041, 0)
		r.Set(24041, false)
		return
	}
	r.Set(22041, m.To)
	r.Set(23041, m.End)
	r.Set(24041, m.Back)
}
func WarHomeViews(roles map[string]*storage.Role) []any {
	out := []any{}
	for _, r := range roles {
		if Get(r, 23041) > 0 {
			m, err := readPrivate[*warHomeMove](r, "war:home-move")
			if err == nil && m != nil {
				out = append(out, map[string]any{"playerId": r.ID, "capital": false, "from": m.From, "to": m.To, "arriveTime": m.End, "back": m.Back})
			}
		}
	}
	return out
}
func (e *Engine) WarHomeSync(shared *storage.Role, roles map[string]*storage.Role) error {
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	for _, r := range roles {
		m, er := readPrivate[*warHomeMove](r, "war:home-move")
		if er != nil {
			return er
		}
		if m == nil {
			continue
		}
		g := u.ForRole(r.ID)
		valid := g != nil && g.ID == m.Union && Get(r, 63041) == m.Round && e.Config.Get("WarCity", m.To).N("map") == Get(r, 71041)
		if !valid {
			warHomeFields(r, nil)
			if er = writePrivate(r, "war:home-move", (*warHomeMove)(nil)); er != nil {
				return er
			}
			continue
		}
		if e.Sec() >= m.End {
			owns := m.Back || m.To == Get(r, 25041)
			if c := w.Cities[m.To]; c != nil && c.Round == m.Round && c.Owner == m.Union {
				owns = true
			}
			if owns && !m.Back {
				if er = warSetHome(r, m.To); er != nil {
					return er
				}
			}
			warHomeFields(r, nil)
			if er = writePrivate(r, "war:home-move", (*warHomeMove)(nil)); er != nil {
				return er
			}
		} else {
			warHomeFields(r, m)
		}
	}
	return nil
}
func (e *Engine) WarHome(shared, r *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	if err = e.WarHomeSync(shared, roles); err != nil {
		return nil, err
	}
	m, err := readPrivate[*warHomeMove](r, "war:home-move")
	if err != nil {
		return nil, err
	}
	if op == "cancelMoveHome" {
		if m == nil || m.Back {
			return nil, Deny("no outbound home move")
		}
		duration := e.Config.Constants.N("WAR_BACK_DURATION")
		if duration <= 0 {
			return nil, Deny("return duration missing")
		}
		m.From, m.To = m.To, m.From
		m.End = e.Sec() + duration
		m.Back = true
		warHomeFields(r, m)
		return true, writePrivate(r, "war:home-move", m)
	}
	if op == "moveHomeFinish" {
		if m == nil || m.Back {
			return nil, Deny("no outbound home move")
		}
		w, er := readWarTerritory(shared)
		if er != nil {
			return nil, er
		}
		owns := m.To == Get(r, 25041)
		if c := w.Cities[m.To]; c != nil && c.Round == m.Round && c.Owner == g.ID {
			owns = true
		}
		if !owns {
			return nil, Deny("destination no longer belongs to guild")
		}
		for _, other := range roles {
			attacks, er := readWarAssaults(other)
			if er != nil {
				return nil, er
			}
			for _, a := range attacks {
				if !a.Finished && a.Round == m.Round && a.City == m.To {
					return nil, Deny("destination is under siege")
				}
			}
		}
		item, cost := e.Config.Constants.N("WAR_MOVE_HOME_ITEM"), e.Config.Constants.N("WAR_MOVE_HOME_COST")
		if item <= 0 || cost <= 0 {
			return nil, Deny("home speed cost missing")
		}
		if err = Spend(r, item, cost); err != nil {
			return nil, err
		}
		if err = warSetHome(r, m.To); err != nil {
			return nil, err
		}
		warHomeFields(r, nil)
		return true, writePrivate(r, "war:home-move", (*warHomeMove)(nil))
	}
	if op != "moveHome" {
		return nil, Deny("unknown home operation")
	}
	if m != nil {
		return nil, Deny("home already moving")
	}
	if Get(r, 16042) != 12 || Get(r, 48041) > e.Sec() {
		return nil, Deny("home move unavailable")
	}
	target := args.N("tid")
	city := e.Config.Get("WarCity", target)
	if city == nil || city.N("map") != Get(r, 71041) || target == Get(r, 21041) {
		return nil, Deny("invalid home destination")
	}
	for kind := int64(1); kind <= 4; kind++ {
		state := Get(r, Key(89041, kind))
		if state != 0 && state != 3 && state != 8 {
			return nil, Deny("recall all troops before moving")
		}
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	owns := target == Get(r, 25041)
	if c := w.Cities[target]; c != nil && c.Round == Get(r, 63041) && c.Owner == g.ID {
		owns = true
	}
	if !owns {
		return nil, Deny("guild does not own destination")
	}
	if target != Get(r, 25041) {
		limit := int64(0)
		for _, row := range e.Config.Tables["WarCityLevel"] {
			if row.N("map") == city.N("map") && row.N("lv") == city.N("lv") {
				limit = row.N("mem_limit")
			}
		}
		occupied := int64(0)
		for _, member := range g.Members {
			other := roles[member.Account]
			if other == nil {
				return nil, ErrUnionParticipants
			}
			if Get(other, 21041) == target || Get(other, 22041) == target {
				occupied++
			}
		}
		if limit <= 0 || occupied >= limit {
			return nil, Deny("destination member capacity")
		}
	}
	duration := e.Config.Constants.N("WAR_MOVE_HOME_DURATION")
	if duration <= 0 {
		return nil, Deny("home duration missing")
	}
	m = &warHomeMove{Union: g.ID, Round: Get(r, 63041), From: Get(r, 21041), To: target, End: e.Sec() + duration}
	warHomeFields(r, m)
	return true, writePrivate(r, "war:home-move", m)
}
