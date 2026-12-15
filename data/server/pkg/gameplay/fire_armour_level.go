package gameplay

import (
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Only the already implemented book and potential producers are included here.
// Original Prop 122/127 truncate=1 means ceil, not floor.
func (e *Engine) fireArmourProps(r *storage.Role, giant int64) ([2]int64, error) {
	var flat, rate [2]int64
	apply := func(effect, arg, value int64) error {
		row := e.Config.Get("Effect", effect)
		prop := row.N("prop")
		if prop != 120 && prop != 121 && prop != 125 && prop != 126 {
			return nil
		}
		match := false
		switch row.N("code_range") {
		case 2:
			match = arg == giant
		case 111:
			match = true
		case 114:
			match = arg == e.Config.Get("Giant", giant).N("soldier_type")
		default:
			return Deny("unsupported fire armour property scope")
		}
		if !match {
			return nil
		}
		if value < 0 || value > 1e12 {
			return Deny("invalid fire armour value")
		}
		i := 0
		if prop >= 125 {
			i = 1
		}
		if prop == 121 || prop == 126 {
			rate[i] += value
		} else {
			flat[i] += value
		}
		return nil
	}
	if err := e.bookEffects(r, apply); err != nil {
		return [2]int64{}, err
	}
	if err := e.petPotentialEffects(r, apply); err != nil {
		return [2]int64{}, err
	}
	var result [2]int64
	for i := range result {
		v := math.Ceil(float64(flat[i]) * (1000 + float64(rate[i])) / 1000)
		if v < 0 || v > 9e12 {
			return result, Deny("fire armour overflow")
		}
		result[i] = int64(v)
	}
	return result, nil
}

func (e *Engine) FireArmourDerived(r *storage.Role) error {
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		v, err := e.fireArmourProps(r, id)
		if err != nil {
			return err
		}
		r.Set(Key(86099, id), v[0])
		r.Set(Key(87099, id), v[1])
	}
	return nil
}

func (e *Engine) fireArmourTotal(r *storage.Role, giants []int64) ([2]int64, error) {
	var out [2]int64
	seen := map[int64]bool{}
	for _, id := range giants {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if Get(r, Key(1022, id)) == 0 {
			return out, Deny("unowned fire armour giant")
		}
		v, err := e.fireArmourProps(r, id)
		if err != nil {
			return out, err
		}
		out[0] += v[0]
		out[1] += v[1]
	}
	return out, nil
}
func (e *Engine) fireArmourLevelRow(kind, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["FirePowerArmourLv"] {
		if row.N("build") == kind && row.N("lv") == lv {
			return row
		}
	}
	return nil
}
func (e *Engine) fireArmourPreset(r *storage.Role) (FormationInfo, int, error) {
	p, err := e.FormationData(r)
	if err != nil {
		return p, -1, err
	}
	if len(p.Formations) == 0 {
		if err = e.FormationSync(r); err != nil {
			return p, -1, err
		}
		p, err = e.FormationData(r)
		if err != nil {
			return p, -1, err
		}
	}
	used := -1
	for i, f := range p.Formations {
		if f.Used {
			if used >= 0 {
				return p, -1, Deny("multiple active formations")
			}
			used = i
		}
	}
	if used < 0 {
		return p, -1, Deny("missing active formation")
	}
	return p, used, nil
}

func (e *Engine) FireArmourLevelUp(r *storage.Role, kind int64) (int64, error) {
	if kind != 1001 && kind != 2001 {
		return 0, Deny("invalid fire armour type")
	}
	// All writes, including lazy formation initialization, commit only on success.
	c := songAutoClone(r)
	p, i, err := e.fireArmourPreset(c)
	if err != nil {
		return 0, err
	}
	f := &p.Formations[i]
	current := f.FirePowerMaxLevel
	index := 0
	if kind == 2001 {
		current = f.ArmourMaxLevel
		index = 1
	}
	current = max(1, current)
	next := e.fireArmourLevelRow(kind, current+1)
	if next == nil {
		return 0, Deny("fire armour level maximum")
	}
	ids := []int64{}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") == 0 {
			ids = append(ids, Get(c, Key(1024, slot.N("tid"))))
		}
	}
	v, err := e.fireArmourTotal(c, ids)
	if err != nil {
		return 0, err
	}
	if v[index] < next.N("need_value") {
		return 0, Deny("insufficient formation fire armour")
	}
	if index == 0 {
		f.FirePowerMaxLevel = current + 1
	} else {
		f.ArmourMaxLevel = current + 1
	}
	if err = writePrivate(c, FormationKey, p); err != nil {
		return 0, err
	}
	*r = *c
	return current + 1, nil
}

func (e *Engine) FireArmourLevelTeam(r *storage.Role, team *battle.Team) error {
	if len(team.Giants) == 0 {
		return nil
	}
	p, err := e.FormationData(r)
	if err != nil {
		return err
	}
	if len(p.Formations) == 0 {
		return nil
	}
	i := -1
	for n, f := range p.Formations {
		if f.Used {
			if i >= 0 {
				return Deny("multiple active formations")
			}
			i = n
		}
	}
	if i < 0 {
		return Deny("missing active formation")
	}
	if p.Formations[i].FirePowerMaxLevel == 0 && p.Formations[i].ArmourMaxLevel == 0 {
		return nil
	}
	ids := []int64{}
	for _, g := range team.Giants {
		ids = append(ids, g.Tid)
	}
	totals, err := e.fireArmourTotal(r, ids)
	if err != nil {
		return err
	}
	limits := [2]int64{p.Formations[i].FirePowerMaxLevel, p.Formations[i].ArmourMaxLevel}
	for j, kind := range []int64{1001, 2001} {
		// No new passive baseline for roles that have never upgraded this route.
		if limits[j] == 0 {
			continue
		}
		// Saved level is a cap. The fighting level is the highest configured
		// row the formation's fire/armour total still pays for.
		lv := int64(1)
		for _, row := range e.Config.Tables["FirePowerArmourLv"] {
			if row.N("build") != kind || row.N("lv") < 1 || row.N("lv") > limits[j] || row.N("lv") < lv {
				continue
			}
			if totals[j] >= row.N("need_value") {
				lv = row.N("lv")
			}
		}
		row := e.fireArmourLevelRow(kind, lv)
		attrs := e.Config.Get("FirePowerArmour", kind).A("fight_attr_list")
		if len(attrs) != 2 || row == nil {
			return Deny("missing fire armour configuration")
		}
		if team.Bonuses == nil {
			team.Bonuses = map[int64]int64{}
		}
		team.Bonuses[gameconfig.Number(attrs[0])] += row.N("power_lv")
		team.Bonuses[gameconfig.Number(attrs[1])] += row.N("penetration_lv")
	}
	return nil
}
