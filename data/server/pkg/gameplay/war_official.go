package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type WarOfficialState struct {
	Round, King, Owner int64
	Jobs               map[int64]int64
}
type WarOfficialStamp struct{ Round, Union, End int64 }

func (e *Engine) warOfficialExpire(r *storage.Role) error {
	if Get(r, 1042) == 0 {
		return nil
	}
	stamp, err := readPrivate[WarOfficialStamp](r, "war:official-stamp")
	if err != nil {
		return err
	}
	if stamp.Round != Get(r, 63041) || stamp.Union == 0 || stamp.Union != Get(r, 1052) || e.Sec() >= stamp.End {
		r.Set(1042, 0)
		for raw := range r.Attributes {
			key, er := strconv.ParseInt(raw, 10, 64)
			if er == nil && key >= 100000 && key%100000 == 15042 {
				r.Set(key, 0)
			}
		}
	}
	return nil
}

func (e *Engine) WarOfficialSync(shared, actor *storage.Role, roles map[string]*storage.Role) error {
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	state, err := readPrivate[WarOfficialState](shared, "war:official:v1")
	if err != nil {
		return err
	}
	round := Get(actor, 63041)
	if state.Round > round {
		return Deny("stale official round")
	}
	center := e.Config.Get("WarMap", Get(actor, 71041)).N("center_city")
	owner, king := int64(0), int64(0)
	if c := w.Cities[center]; c != nil && c.Round == round && c.Owner > 0 {
		if g := u.Guilds[c.Owner]; g != nil {
			if _, ok := g.Members[g.Leader]; ok {
				owner, king = g.ID, g.Leader
			}
		}
	}
	if state.Round != round || state.Owner != owner || state.King != king {
		state = WarOfficialState{Round: round, Owner: owner, King: king, Jobs: map[int64]int64{}}
	}
	if state.Jobs == nil {
		state.Jobs = map[int64]int64{}
	}
	if king != 0 {
		state.Jobs[1] = king
	} else {
		delete(state.Jobs, 1)
	}
	for job, id := range state.Jobs {
		g := u.ForRole(id)
		if g == nil || e.WarUnionQualification(g) != nil || e.Config.Get("WarOfficial", job) == nil {
			delete(state.Jobs, job)
		}
	}
	for _, g := range u.Guilds {
		for _, m := range g.Members {
			if r := roles[m.Account]; r == nil || r.ID != m.ID {
				return ErrUnionParticipants
			}
		}
	}
	for acc, r := range roles {
		if acc == shared.Account {
			continue
		}
		previousJob := Get(r, 1042)
		for raw := range r.Attributes {
			key, er := strconv.ParseInt(raw, 10, 64)
			if er == nil && key >= 100000 && key%100000 == 15042 {
				r.Set(key, 0)
			}
		}
		r.Set(1042, 0)
		for job, id := range state.Jobs {
			r.Set(Key(15042, job), id)
			if r.ID == id {
				r.Set(1042, job)
			}
		}
		if err = writePrivate(r, "war:official-stamp", WarOfficialStamp{Round: round, Union: Get(r, 1052), End: Get(r, 39041)}); err != nil {
			return err
		}
		if previousJob != Get(r, 1042) {
			if err = e.Sync(r); err != nil {
				return err
			}
		}
	}
	return writePrivate(shared, "war:official:v1", state)
}

func (e *Engine) WarOfficialCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if own == nil {
		return nil, Deny("actual guild required")
	}
	if err = e.WarUnionQualification(own); err != nil {
		return nil, err
	}
	if err = e.WarOfficialSync(shared, actor, roles); err != nil {
		return nil, err
	}
	state, err := readPrivate[WarOfficialState](shared, "war:official:v1")
	if err != nil {
		return nil, err
	}
	eligible := func(g *UnionData) bool { return e.WarUnionQualification(g) == nil }
	switch op {
	case "getOfficialList":
		keys := []int64{}
		for job := range state.Jobs {
			keys = append(keys, job)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		out := []any{}
		for _, job := range keys {
			out = append(out, map[string]any{"job": job, "roleId": state.Jobs[job]})
		}
		return map[string]any{"jobList": out}, nil
	case "getJoinUnionInfo":
		ids := []int64{}
		for id, g := range u.Guilds {
			if eligible(g) {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		return ids, nil
	case "getJobAppointList":
		union := args.N("findUnionId")
		text, _ := args["findText"].(string)
		text = strings.TrimSpace(text)
		if union != 0 {
			if g := u.Guilds[union]; g == nil || !eligible(g) {
				return nil, Deny("unknown participating union")
			}
		}
		out := []map[string]any{}
		for gid, g := range u.Guilds {
			if !eligible(g) || (union != 0 && union != gid) {
				continue
			}
			for _, m := range g.Members {
				r := roles[m.Account]
				name, _ := r.Attributes["7001"].(string)
				if text != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(text)) && !strings.Contains(strconv.FormatInt(r.ID, 10), text) {
					continue
				}
				out = append(out, map[string]any{"roleId": r.ID, "score": Get(r, 30041)})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["roleId"].(int64) < out[j]["roleId"].(int64) })
		return map[string]any{"roleList": out}, nil
	case "appointJob":
		job, id := args.N("job"), args.N("roleId")
		if state.King == 0 || actor.ID != state.King || state.Jobs[1] != actor.ID {
			return nil, Deny("only actual center king appoints officials")
		}
		if job <= 1 || e.Config.Get("WarOfficial", job) == nil {
			return nil, Deny("invalid appointable official")
		}
		if id == actor.ID {
			return nil, Deny("king cannot hold another official position")
		}
		if id != 0 {
			g := u.ForRole(id)
			if g == nil || !eligible(g) {
				return nil, Deny("official requires participating role")
			}
			for old, rid := range state.Jobs {
				if rid == id {
					delete(state.Jobs, old)
				}
			}
			state.Jobs[job] = id
		} else {
			delete(state.Jobs, job)
		}
		if err = writePrivate(shared, "war:official:v1", state); err != nil {
			return nil, err
		}
		if err = e.WarOfficialSync(shared, actor, roles); err != nil {
			return nil, err
		}
		return true, nil
	}
	return nil, Deny("unknown official command")
}

func (e *Engine) WarOfficialEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	job := Get(r, 1042)
	if job == 0 {
		return nil
	}
	stamp, err := readPrivate[WarOfficialStamp](r, "war:official-stamp")
	if err != nil {
		return err
	}
	if stamp.Round != Get(r, 63041) || stamp.Union == 0 || stamp.Union != Get(r, 1052) || e.Sec() >= stamp.End {
		return nil
	}
	row := e.Config.Get("WarOfficial", job)
	if row == nil {
		return Deny("unknown official effect")
	}
	ids, levels := row.A("skills"), row.A("skills_lv")
	if len(ids) != len(levels) {
		return Deny("official skills mismatch")
	}
	for i, raw := range ids {
		id := gameconfig.Number(raw)
		s := e.Config.Get("Skill", id)
		if s == nil {
			return Deny("unknown official skill")
		}
		v, er := e.SkillValue(id, gameconfig.Number(levels[i]))
		if er != nil {
			return er
		}
		if er = apply(s.N("effect"), s.N("effect_arg"), v); er != nil {
			return er
		}
	}
	return nil
}
