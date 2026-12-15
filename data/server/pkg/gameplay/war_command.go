package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Guild-owned appointments and notices persist until revoked or membership ends.
// Original reset policy is unavailable; this local policy does not confer official jobs.
type WarCommandState struct {
	Commanders map[int64]bool
	Targets    map[int64]string
}

func (e *Engine) projectWarCommand(r *storage.Role, g *UnionData) {
	for raw := range r.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id >= 100000 {
			if id%100000 == 19041 {
				r.Set(id, false)
			}
			if id%100000 == 15041 {
				r.Set(id, "")
			}
		}
	}
	if g == nil || g.WarCommand == nil {
		return
	}
	for id := range g.WarCommand.Commanders {
		if _, ok := g.Members[id]; !ok {
			delete(g.WarCommand.Commanders, id)
			continue
		}
		if g.WarCommand.Commanders[id] {
			r.Set(Key(19041, id), true)
		}
	}
	for city, text := range g.WarCommand.Targets {
		if row := e.Config.Get("WarCity", city); row != nil && row.N("map") == Get(r, 71041) {
			r.Set(Key(15041, city), text)
		}
	}
}

func (e *Engine) WarCommandCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	for _, m := range g.Members {
		if roles[m.Account] == nil || roles[m.Account].ID != m.ID {
			return nil, ErrUnionParticipants
		}
	}
	if g.WarCommand == nil {
		g.WarCommand = &WarCommandState{}
	}
	c := g.WarCommand
	if c.Commanders == nil {
		c.Commanders = map[int64]bool{}
	}
	if c.Targets == nil {
		c.Targets = map[int64]string{}
	}
	for id := range c.Commanders {
		if _, ok := g.Members[id]; !ok {
			delete(c.Commanders, id)
		}
	}
	for id := range c.Targets {
		if row := e.Config.Get("WarCity", id); row == nil || row.N("map") != Get(actor, 71041) {
			delete(c.Targets, id)
		}
	}
	var out any = true
	switch op {
	case "getMemInfoList":
		members := []any{}
		ids := []int64{}
		for id := range g.Members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			m := g.Members[id]
			r := roles[m.Account]
			members = append(members, map[string]any{"memberId": id, "job": m.Job, "score": Get(r, 30041)})
		}
		out = map[string]any{"memInfoList": members}
	case "appointCommander":
		job := g.Members[actor.ID].Job
		if job != 1 && job != 6 {
			return nil, Deny("commander appointment requires union leader")
		}
		id := args.N("roleId")
		if _, ok := g.Members[id]; !ok {
			return nil, Deny("commander must be actual guild member")
		}
		up, _ := args["up"].(bool)
		if up {
			limit := e.Config.Constants.N("WAR_COMMANDER_LIMIT")
			if limit <= 0 || (!c.Commanders[id] && int64(len(c.Commanders)) >= limit) {
				return nil, Deny("commander limit reached")
			}
			c.Commanders[id] = true
		} else {
			delete(c.Commanders, id)
		}
	case "setTargetCity":
		if !c.Commanders[actor.ID] {
			return nil, Deny("target markers require commander")
		}
		id := args.N("cityTid")
		row := e.Config.Get("WarCity", id)
		if row == nil || row.N("map") != Get(actor, 71041) {
			return nil, Deny("target outside current war map")
		}
		up, _ := args["up"].(bool)
		if up {
			text, _ := args["text"].(string)
			limit, maxText := e.Config.Constants.N("WAR_TARGET_LIMIT"), e.Config.Constants.N("WAR_TARGET_DESC_LIMIT")
			if limit <= 0 || maxText <= 0 || !unionText(text, 1, int(maxText)) {
				return nil, Deny("invalid target notice")
			}
			if c.Targets[id] == "" && int64(len(c.Targets)) >= limit {
				return nil, Deny("target notice limit reached")
			}
			c.Targets[id] = text
		} else {
			delete(c.Targets, id)
		}
	default:
		return nil, Deny("unknown war command")
	}
	for _, m := range g.Members {
		e.projectWarCommand(roles[m.Account], g)
	}
	return out, writePrivate(shared, "unions", u)
}
