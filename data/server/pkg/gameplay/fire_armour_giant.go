package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Count actual matching treasure instances equipped by distinct owned giants in
// the normal formation, following MTreasure.updateGiantAndEffectCount.
func (e *Engine) FireArmourGiantCount(r *storage.Role) (int64, error) {
	s, err := treasureRead(r)
	if err != nil {
		return 0, err
	}
	var count int64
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
		item, ok := s.Items[Get(r, Key(40022, id))]
		if ok && item.GiantID == id && e.Config.Get("Treasure", item.Tid).N("giant") == id {
			count++
		}
	}
	return count, nil
}

func (e *Engine) FireArmourGiantLevelUp(r *storage.Role) error {
	if Get(r, Key(2004, 6144)) == 0 {
		return Deny("treasure resonance locked")
	}
	n, err := e.FireArmourGiantCount(r)
	if err != nil {
		return err
	}
	row := e.Config.Get("FirePowerArmourGiantLv", Get(r, 3166)+1)
	if row == nil {
		return Deny("treasure resonance maximum level")
	}
	kind, args := Args(row["unlock_con"])
	if kind != 326 || len(args) != 1 || n < gameconfig.Number(args[0]) {
		return Deny("not enough matching equipped treasures")
	}
	r.Set(3166, Get(r, 3166)+1)
	return e.FireArmourGiantRefresh(r)
}

func (e *Engine) fireArmourGiantCurrent(r *storage.Role) (int64, error) {
	n, err := e.FireArmourGiantCount(r)
	if err != nil {
		return 0, err
	}
	saved := Get(r, 3166)
	if saved < 0 || saved > int64(len(e.Config.Tables["FirePowerArmourGiantLv"])) {
		return 0, Deny("invalid saved treasure resonance")
	}
	var current int64
	for lv := int64(1); lv <= saved; lv++ {
		row := e.Config.Get("FirePowerArmourGiantLv", lv)
		kind, args := Args(row["unlock_con"])
		if row == nil || kind != 326 || len(args) != 1 {
			return 0, Deny("invalid treasure resonance condition")
		}
		if n < gameconfig.Number(args[0]) {
			break
		}
		current = lv
	}
	return current, nil
}

func (e *Engine) FireArmourGiantRefresh(r *storage.Role) error {
	if Get(r, 3166) == 0 {
		if Get(r, 7166) != 0 {
			r.Set(7166, 0)
		}
		return nil
	}
	lv, err := e.fireArmourGiantCurrent(r)
	if err != nil {
		return err
	}
	r.Set(7166, lv)
	return nil
}

func (e *Engine) FireArmourGiantTeam(r *storage.Role, team *battle.Team) error {
	if Get(r, 3166) == 0 {
		return nil
	}
	lv, err := e.fireArmourGiantCurrent(r)
	if err != nil || lv == 0 {
		return err
	}
	row := e.Config.Get("FirePowerArmourGiantLv", lv)
	effects, params, values := row.A("effect"), row.A("effect_param"), row.A("effect_value")
	if len(effects) == 0 || len(effects) != len(params) || len(effects) != len(values) {
		return Deny("invalid treasure resonance effects")
	}
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	for i, x := range effects {
		effect, arg, value := gameconfig.Number(x), gameconfig.Number(params[i]), gameconfig.Number(values[i])
		if effect != 6008 || (arg != 103 && arg != 104) || value < 0 {
			return Deny("unsupported treasure resonance effect")
		}
		team.Bonuses[arg] += value
	}
	return nil
}
