package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"unicode/utf8"
)

func (e *Engine) sixCampPeakCommands(shared *storage.Role) (map[int64]*SixCampCommand, string, error) {
	start, _, _ := e.activityPeriod()
	key := fmt.Sprintf("six-camp-peak:commands:%d", start)
	v, err := readPrivate[map[int64]*SixCampCommand](shared, key)
	if v == nil {
		v = map[int64]*SixCampCommand{}
	}
	return v, key, err
}
func sixCampPeakProjectCommand(view *storage.Role, c *SixCampCommand) {
	view.Set(59147, "")
	view.Set(60147, 0)
	view.Set(61147, 0)
	if c == nil {
		return
	}
	for _, id := range c.Commanders {
		view.Set(Key(28147, id), true)
	}
	for i, tile := range c.Targets {
		if tile > 0 {
			view.Set(Key(29147, tile), int64(i+1))
		}
	}
	view.Set(59147, c.Text)
	view.Set(60147, c.Type)
	view.Set(61147, c.Tile)
}
func (e *Engine) sixCampPeakSyncCommands(shared *storage.Role, all map[int64]*SixCampPeakMilitary) error {
	commands, key, err := e.sixCampPeakCommands(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	for id, m := range all {
		g := u.ForRole(id)
		m.Command = nil
		if g == nil || g.ID != m.Union {
			continue
		}
		m.Leader = g.Leader
		c := commands[g.ID]
		if c == nil {
			continue
		}
		valid := []int64{}
		for _, pid := range c.Commanders {
			if _, ok := g.Members[pid]; ok && pid != g.Leader {
				valid = append(valid, pid)
			}
		}
		c.Commanders = valid
		m.Command = c
	}
	return writePrivate(shared, key, commands)
}
func (e *Engine) SixCampPeakCommandApply(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": args.N("activityId")})
	if err != nil {
		return nil, err
	}
	rank := gameconfig.Number(base.(map[string]any)["selfRank"])
	start, _, _ := e.activityPeriod()
	if rank < 1 || rank > 12 || e.Sec() < start+24*3600 || e.Sec() >= start+144*3600 {
		return nil, Deny("peak command phase or participant unavailable")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	entry, ok := v.Entered[actor.ID]
	if g == nil || !ok || entry.Union != g.ID || entry.Account != actor.Account {
		return nil, Deny("peak command current entry required")
	}
	commands, key, err := e.sixCampPeakCommands(shared)
	if err != nil {
		return nil, err
	}
	c := commands[g.ID]
	if c == nil {
		c = &SixCampCommand{Commanders: []int64{}, Targets: []int64{0, 0, 0}}
		commands[g.ID] = c
	}
	leader := g.Leader == actor.ID
	commander := false
	for _, id := range c.Commanders {
		if id == actor.ID {
			commander = true
		}
	}
	switch op {
	case "setCommander":
		if !leader {
			return nil, Deny("six camp leader required")
		}
		list := args.A("commanderList")
		if len(list) > 2 {
			return nil, Deny("six camp at most two commanders")
		}
		ids := []int64{}
		seen := map[int64]bool{}
		for _, raw := range list {
			id := gameconfig.Number(raw)
			if _, ok := g.Members[id]; !ok || id == g.Leader || seen[id] || id <= 0 {
				return nil, Deny("six camp commander must be unique current member")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		c.Commanders = ids
	case "setStrategicObj":
		if !leader && !commander {
			return nil, Deny("six camp command permission required")
		}
		tile, kind := args.N("tileTid"), args.N("type")
		text, ok := args["text"].(string)
		if !ok || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 16 || strings.IndexFunc(text, func(r rune) bool { return r < ' ' }) >= 0 {
			return nil, Deny("invalid six camp strategy text")
		}
		if tile == 0 {
			if kind != 0 || text != "" {
				return nil, Deny("invalid clear strategy")
			}
		} else if e.Config.Get("SixCampTile", tile).N("mapType") != 2 || e.Config.Get("SixCampTile", tile).N("city") <= 0 || kind < 1 || kind > 3 {
			return nil, Deny("invalid six camp strategy tile or type")
		}
		c.Tile, c.Type, c.Text = tile, kind, text
		if raw, exists := args["tileList"]; exists {
			list, ok := raw.([]any)
			if !ok || len(list) != 3 {
				return nil, Deny("six camp strategy list needs three slots")
			}
			targets := []int64{}
			seen := map[int64]bool{}
			for _, raw := range list {
				id := gameconfig.Number(raw)
				if id < 0 || (id > 0 && (e.Config.Get("SixCampTile", id).N("mapType") != 2 || seen[id])) {
					return nil, Deny("invalid six camp strategy targets")
				}
				seen[id] = true
				targets = append(targets, id)
			}
			c.Targets = targets
		}
	default:
		return nil, Deny("unknown six camp command")
	}
	if err := writePrivate(shared, key, commands); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}
