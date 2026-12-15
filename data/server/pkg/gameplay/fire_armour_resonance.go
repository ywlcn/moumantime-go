//go:build fire_armour_candidate

package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// These counters are derived from actual equipped instances and the normal
// formation, matching MTreasure.updateGiantAndEffectCount (not all owned items).
func (e *Engine) fireArmourCounts(r *storage.Role) (int64, int64, bool, error) {
	s, err := treasureRead(r)
	if err != nil {
		return 0, 0, false, err
	}
	var giant, effect int64
	unlock := false
	for _, item := range s.Items {
		for _, special := range item.SpecialEffectMap {
			if e.Config.Get("TreasureEffectItem", special.SpecialEffectID).N("giantId") > 0 {
				unlock = true
			}
		}
	}
	seen := map[int64]bool{}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id <= 0 || seen[id] || Get(r, Key(1022, id)) == 0 {
			continue
		}
		seen[id] = true
		tid := Get(r, Key(40022, id))
		item, ok := s.Items[tid]
		if !ok || item.GiantID != id {
			continue
		}
		if e.Config.Get("Treasure", item.Tid).N("giant") == id {
			giant++
		}
		for _, special := range item.SpecialEffectMap {
			if e.Config.Get("TreasureEffectItem", special.SpecialEffectID).N("giantId") == id {
				effect++
				break
			}
		}
	}
	return giant, effect, unlock, nil
}

func (e *Engine) FireArmourValue(r *storage.Role, kind int64) (int64, bool, error) {
	if kind != 326 && kind != 327 {
		return 0, false, nil
	}
	g, f, _, err := e.fireArmourCounts(r)
	if kind == 326 {
		return g, true, err
	}
	return f, true, err
}

func (e *Engine) FireArmourResonance(r *storage.Role, op string) (any, error) {
	c := songAutoClone(r)
	g, f, unlocked, err := e.fireArmourCounts(c)
	if err != nil {
		return nil, err
	}
	table, key, count := "FirePowerArmourGiantLv", int64(3166), g
	switch op {
	case "giantLevelUp":
		if Get(c, Key(2004, 6144)) == 0 {
			return nil, Deny("treasure resonance locked")
		}
	case "effectLevelUp":
		table, key, count = "FirePowerArmourEffectLv", 4166, f
		if Get(c, Key(2004, 5103)) == 0 || !unlocked {
			return nil, Deny("treasure special resonance locked")
		}
	default:
		return nil, Deny("unknown fire armour resonance")
	}
	next := Get(c, key) + 1
	row := e.Config.Get(table, next)
	if row == nil {
		return nil, Deny("fire armour resonance max level")
	}
	kind, args := Args(row["unlock_con"])
	if kind != 326 && kind != 327 || len(args) != 1 || count < gameconfig.Number(args[0]) {
		return nil, Deny("not enough equipped matching treasures")
	}
	c.Set(key, next)
	if err := e.FireArmourRefresh(c); err != nil {
		return nil, err
	}
	*r = *c
	return map[string]any{}, nil
}

func (e *Engine) FireArmourEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	g, f, _, err := e.fireArmourCounts(r)
	if err != nil {
		return err
	}
	for _, spec := range []struct {
		table      string
		key, count int64
	}{{"FirePowerArmourGiantLv", 3166, g}, {"FirePowerArmourEffectLv", 4166, f}} {
		level := int64(0)
		for n := int64(1); n <= Get(r, spec.key); n++ {
			row := e.Config.Get(spec.table, n)
			if row == nil {
				return Deny("invalid saved resonance level")
			}
			_, args := Args(row["unlock_con"])
			if len(args) != 1 || spec.count < gameconfig.Number(args[0]) {
				break
			}
			level = n
		}
		if level == 0 {
			continue
		}
		row := e.Config.Get(spec.table, level)
		effects, params, values := row.A("effect"), row.A("effect_param"), row.A("effect_value")
		if len(effects) != len(params) || len(effects) != len(values) {
			return Deny("invalid resonance effects")
		}
		for i := range effects {
			if err := apply(gameconfig.Number(effects[i]), gameconfig.Number(params[i]), gameconfig.Number(values[i])); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) FireArmourRefresh(r *storage.Role) error {
	g, f, _, err := e.fireArmourCounts(r)
	if err != nil {
		return err
	}
	for _, spec := range []struct {
		table           string
		key, cur, count int64
	}{{"FirePowerArmourGiantLv", 3166, 7166, g}, {"FirePowerArmourEffectLv", 4166, 8166, f}} {
		level := int64(0)
		for n := int64(1); n <= Get(r, spec.key); n++ {
			row := e.Config.Get(spec.table, n)
			if row == nil {
				return Deny("invalid saved resonance level")
			}
			_, args := Args(row["unlock_con"])
			if len(args) != 1 || spec.count < gameconfig.Number(args[0]) {
				break
			}
			level = n
		}
		r.Set(spec.cur, level)
	}
	return nil
}

func (e *Engine) FireArmourTeam(r *storage.Role, team *battle.Team) error {
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	return e.FireArmourEffects(r, func(effect, arg, value int64) error {
		if effect != 6008 {
			return Deny("unsupported resonance battle effect")
		}
		team.Bonuses[arg] += value
		return nil
	})
}
