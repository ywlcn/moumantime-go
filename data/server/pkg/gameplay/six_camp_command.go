package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"unicode/utf8"
)

type SixCampCommand struct {
	Commanders []int64
	Targets    []int64
	Tile, Type int64
	Text       string
}

func (e *Engine) sixCampCommands(shared *storage.Role) (map[int64]*SixCampCommand, string, error) {
	start, _, _ := e.activityPeriod()
	key := fmt.Sprintf("six-camp:commands:%d", start)
	v, err := readPrivate[map[int64]*SixCampCommand](shared, key)
	if v == nil {
		v = map[int64]*SixCampCommand{}
	}
	return v, key, err
}
func (e *Engine) SixCampCommandProject(shared, actor *storage.Role) error {
	for raw := range actor.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && (id%100000 == 28147 || id%100000 == 29147) {
			actor.Set(id, 0)
		}
	}
	actor.Set(27147, 0)
	actor.Set(59147, "")
	actor.Set(60147, 0)
	actor.Set(61147, 0)
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil
	}
	actor.Set(27147, g.Leader)
	commands, key, err := e.sixCampCommands(shared)
	if err != nil {
		return err
	}
	c := commands[g.ID]
	if c == nil {
		return nil
	}
	valid := []int64{}
	for _, id := range c.Commanders {
		if _, ok := g.Members[id]; ok && id != g.Leader {
			valid = append(valid, id)
			actor.Set(Key(28147, id), true)
		}
	}
	c.Commanders = valid
	for index, tile := range c.Targets {
		if tile > 0 {
			actor.Set(Key(29147, tile), int64(index+1))
		}
	}
	actor.Set(59147, c.Text)
	actor.Set(60147, c.Type)
	actor.Set(61147, c.Tile)
	return writePrivate(shared, key, commands)
}
func (e *Engine) SixCampCommandApply(shared, actor *storage.Role, op string, args gameconfig.Row) error {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.EnteredUnion[actor.ID] != g.ID {
		return Deny("six camp current entry required")
	}
	actor.Set(27147, g.Leader)
	commands, key, err := e.sixCampCommands(shared)
	if err != nil {
		return err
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
			return Deny("six camp leader required")
		}
		list := args.A("commanderList")
		if len(list) > 2 {
			return Deny("six camp at most two commanders")
		}
		ids := []int64{}
		seen := map[int64]bool{}
		for _, raw := range list {
			id := gameconfig.Number(raw)
			if _, ok := g.Members[id]; !ok || id == g.Leader || seen[id] || id <= 0 {
				return Deny("six camp commander must be unique current member")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		c.Commanders = ids
	case "setStrategicObj":
		if !leader && !commander {
			return Deny("six camp command permission required")
		}
		tile, kind := args.N("tileTid"), args.N("type")
		text, ok := args["text"].(string)
		if !ok || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 16 || strings.IndexFunc(text, func(r rune) bool { return r < ' ' }) >= 0 {
			return Deny("invalid six camp strategy text")
		}
		if tile == 0 {
			if kind != 0 || text != "" {
				return Deny("invalid clear strategy")
			}
		} else if e.Config.Get("SixCampTile", tile).N("mapType") != 1 || e.Config.Get("SixCampTile", tile).N("city") <= 0 || kind < 1 || kind > 3 {
			return Deny("invalid six camp strategy tile or type")
		}
		c.Tile, c.Type, c.Text = tile, kind, text
		if raw, exists := args["tileList"]; exists {
			list, ok := raw.([]any)
			if !ok || len(list) != 3 {
				return Deny("six camp strategy list needs three slots")
			}
			targets := []int64{}
			seen := map[int64]bool{}
			for _, raw := range list {
				id := gameconfig.Number(raw)
				if id < 0 || (id > 0 && (e.Config.Get("SixCampTile", id).N("mapType") != 1 || seen[id])) {
					return Deny("invalid six camp strategy targets")
				}
				seen[id] = true
				targets = append(targets, id)
			}
			c.Targets = targets
		}
	default:
		return Deny("unknown six camp command")
	}
	return writePrivate(shared, key, commands)
}
