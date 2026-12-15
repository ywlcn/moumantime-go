package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type WarMovement struct {
	Kind, UnionID, Round, State, Start, Target, Begin, End int64
	Path                                                   []int64
}

func (e *Engine) WarMovementSync(r *storage.Role) error { _, err := e.warMovementSync(r); return err }

func (e *Engine) returnWarMovement(r *storage.Role, m *WarMovement) {
	if m.State == 8 {
		m.State = 0
		m.Start = Get(r, 21041)
		m.Target = m.Start
		m.Path = []int64{}
		m.Begin = 0
		m.End = 0
		return
	}
	full := max(int64(1), int64(len(m.Path)-1)*e.Config.Constants.N("WAR_MOVE_DURATION"))
	elapsed := full
	if m.State == 1 {
		full = max(int64(1), m.End-m.Begin)
		elapsed = max(int64(1), min(full, e.Sec()-m.Begin))
	}
	for i, j := 0, len(m.Path)-1; i < j; i, j = i+1, j-1 {
		m.Path[i], m.Path[j] = m.Path[j], m.Path[i]
	}
	m.Start, m.Target = m.Target, Get(r, 21041)
	m.State = 2
	m.Begin = e.Sec() - (full - elapsed)
	m.End = e.Sec() + elapsed
}

func (e *Engine) warMovementSync(r *storage.Role) (map[int64]*WarMovement, error) {
	all, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	if all == nil {
		return map[int64]*WarMovement{}, nil
	}
	for kind, m := range all {
		if m == nil {
			return nil, Deny("invalid durable war movement")
		}
		if m.Round == 0 {
			m.Round = Get(r, 63041)
		}
		if (m.UnionID != Get(r, 1052) || m.Round != Get(r, 63041)) && (m.State == 1 || m.State == 6 || m.State == 8) {
			e.returnWarMovement(r, m)
			r.Set(Key(89041, kind), m.State)
		}
		if (m.State == 1 || m.State == 2) && m.End <= e.Sec() {
			if m.State == 2 {
				m.State = 0
				m.Target = Get(r, 21041)
			} else if m.Target == Get(r, 21041) {
				m.State = 8
			} else {
				m.State = 6
			}
			m.Begin = 0
			m.End = 0
			if m.State != 6 {
				m.Path = []int64{}
			}
			r.Set(Key(89041, kind), m.State)
		}
	}
	return all, writePrivate(r, "war:movement", all)
}

func warMovementView(r *storage.Role, m *WarMovement) map[string]any {
	return map[string]any{"roleId": r.ID, "unionId": m.UnionID, "soldierType": m.Kind, "soldierCount": Get(r, Key(90041, m.Kind)), "state": m.State, "targetType": int64(0), "targetParam": int64(0), "start": m.Start, "target": m.Target, "startTime": m.Begin, "endTime": m.End, "pathList": m.Path, "food": Get(r, Key(91041, m.Kind))}
}

func (e *Engine) WarMovementTeams(r *storage.Role) ([]any, error) {
	all, err := e.warMovementSync(r)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for kind, m := range all {
		if Get(r, Key(89041, kind)) == m.State && m.State != 0 {
			out = append(out, warMovementView(r, m))
		}
	}
	return out, nil
}

func WarMovementSnapshot(r *storage.Role) ([]any, error) {
	all, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for kind, m := range all {
		if m != nil && Get(r, Key(89041, kind)) == m.State {
			out = append(out, warMovementView(r, m))
		}
	}
	return out, nil
}

func (e *Engine) WarMovementCommand(shared, r *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if op != "recallTeam" {
		if err = e.WarUnionQualification(g); err != nil {
			return nil, err
		}
	}
	all, err := e.warMovementSync(r)
	if err != nil {
		return nil, err
	}
	kind := args.N("soldierType")
	if op == "recallTeam" {
		kind = args.N("tid")
	}
	count := Get(r, Key(90041, kind))
	if _, err = e.WarSoldierProjection(r, kind, count); err != nil {
		return nil, err
	}
	state := Get(r, Key(89041, kind))
	home := Get(r, 21041)
	m := all[kind]
	if op == "recallTeam" {
		if m == nil || m.State != state || (state != 1 && state != 6 && state != 8) {
			return nil, Deny("team cannot recall")
		}
		e.returnWarMovement(r, m)
	} else {
		if state != 0 && state != 3 {
			return nil, Deny("team already deployed")
		}
		if count <= 0 {
			return nil, Deny("no soldiers")
		}
		limits := e.Config.Constants.A("WAR_DISPATCH_LIMIT")
		minimum := int64(0)
		if len(limits) >= 2 {
			minimum = gameconfig.Number(limits[0])*Get(r, Key(37041, kind))/1000 + gameconfig.Number(limits[1])
		}
		morale := min(e.Config.Constants.N("WAR_MORALE_MAX"), max(int64(0), Get(r, 64041)+max(int64(0), e.Sec()-Get(r, 65041))/max(int64(1), e.Config.Constants.N("WAR_MORALE_RECOVERY_SEC"))))
		needs, rates := e.Config.Constants.A("WAR_MORALE_NEED_MIN"), e.Config.Constants.A("WAR_MORALE_SOLDIER_RATE")
		for i, n := range needs {
			if morale >= gameconfig.Number(n) && i < len(rates) {
				minimum = max(minimum, Get(r, Key(37041, kind))*gameconfig.Number(rates[i])/1000)
				break
			}
		}
		if count < minimum {
			return nil, Deny("dispatch soldiers below configured minimum")
		}
		m = &WarMovement{Kind: kind, UnionID: g.ID, Round: Get(r, 63041), State: 8, Start: home, Target: home, Path: []int64{}}
		if op == "homeDefend" {
			if args.N("count") != count {
				return nil, Deny("defense count must match actual soldiers")
			}
		} else if op == "defend" {
			path := []int64{}
			for _, v := range args.A("pathList") {
				path = append(path, gameconfig.Number(v))
			}
			if len(path) == 0 {
				return nil, Deny("empty defense route")
			}
			target := path[len(path)-1]
			duration, er := e.warCityPath(r, target, path)
			if er != nil {
				return nil, er
			}
			// Friendly authority comes from current guild members' durable home/capital, never a client camp flag.
			friendly := map[int64]bool{}
			for _, member := range g.Members {
				p := roles[member.Account]
				if p == nil {
					return nil, ErrUnionParticipants
				}
				friendly[Get(p, 21041)] = true
				friendly[Get(p, 25041)] = true
			}
			territory, er := readWarTerritory(shared)
			if er != nil {
				return nil, er
			}
			for city, c := range territory.Cities {
				if c.Round == Get(r, 63041) && c.Owner == g.ID {
					friendly[city] = true
				}
			}
			for _, city := range path {
				if !friendly[city] {
					return nil, Deny("defense route is not friendly territory")
				}
			}
			m.Target = target
			m.Path = path
			m.State = 1
			m.Begin = e.Sec()
			m.End = e.Sec() + max(int64(1), duration)
		} else {
			return nil, Deny("unknown movement operation")
		}
		all[kind] = m
	}
	r.Set(Key(89041, kind), m.State)
	if err = writePrivate(r, "war:movement", all); err != nil {
		return nil, err
	}
	return warMovementView(r, m), nil
}

// Original calcMoveDuration uses path edges for City/Car; mass paths keep the extra endpoint.
func (e *Engine) warCityPath(r *storage.Role, city int64, path []int64) (int64, error) {
	d, err := e.warMassPath(r, city, path)
	if err != nil {
		return 0, err
	}
	return max(int64(0), d-e.Config.Constants.N("WAR_MOVE_DURATION")), nil
}
