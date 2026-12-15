package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) ployMythType(id int64) int64 {
	if e.Config.Get("Item", id).N("quality") <= 5 || e.Config.Get("Ploy", id) == nil {
		return 0
	}
	if e.Config.Get("Ploy", id).N("childType") >= 4 {
		return 2
	}
	return 1
}
func (e *Engine) ployMythUnlocked(r *storage.Role, id int64) bool {
	if Get(r, Key(2004, 5005)) == 0 || e.ployMythType(id) == 0 {
		return false
	}
	for _, group := range e.Config.Tables["BestPloyGroup"] {
		for _, raw := range group.A("ploy") {
			if gameconfig.Number(raw) == id {
				return Get(r, Key(2004, group.N("mod"))) > 0
			}
		}
	}
	return false
}
func (e *Engine) ployMythLevel(id, level int64) gameconfig.Row {
	for _, row := range e.Config.Tables["MythPloySkill"] {
		if row.N("type") == e.ployMythType(id) && row.N("level") == level {
			return row
		}
	}
	return nil
}
func (e *Engine) ployMythSkillCheck(ids []any) error {
	for _, raw := range ids {
		row := e.Config.Get("Skill", gameconfig.Number(raw))
		if row == nil {
			return Deny("unknown mythic strategy skill")
		}
		switch row.N("effect") {
		case 6007:
			// Flat team combat props (126/127 armour-break style) land on Bonuses.
			if arg := row.N("effect_arg"); arg != 126 && arg != 127 {
				return Deny("mythic strategy flat battle property consumer unavailable")
			}
		case 6008:
			// Ratio props: damage done/taken (103/104) and team-pve pierce (155/156).
			arg := row.N("effect_arg")
			if arg != 103 && arg != 104 && arg != 155 && arg != 156 {
				return Deny("mythic strategy battle property consumer unavailable")
			}
		}
	}
	return nil
}
func (e *Engine) ployMythStageCheck(id, level int64) error {
	row := e.ployMythLevel(id, level)
	if row == nil || len(row.A("effectLv")) != 3 || len(row.A("fightLv")) != 3 {
		return Deny("mythic strategy level unavailable")
	}
	prefix := "MYTH_GENERAL_SKILL_"
	if e.ployMythType(id) == 2 {
		prefix = "ECONOMY_" + prefix
	}
	for index, raw := range row.A("effectLv") {
		if gameconfig.Number(raw) > 0 {
			skills := e.Config.Constants.A(fmt.Sprintf("%s%d", prefix, 2*index+1))
			if len(skills) == 0 {
				return Deny("mythic strategy skill group unavailable")
			}
			if err := e.ployMythSkillCheck(skills); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *Engine) PloyMythFront(r *storage.Role, id int64) error {
	row := e.Config.Get("MythPloyFront", id)
	myth := row.N("myth_ploy")
	if row == nil || !e.ployMythUnlocked(r, myth) || Get(r, Key(21122, id)) > 0 || Get(r, Key(16122, myth)) > 0 {
		return Deny("mythic strategy prerequisite unavailable")
	}
	if err := e.ployMythSkillCheck(row.A("skills")); err != nil {
		return err
	}
	if row.N("cost_count") < 1 || Get(r, Key(13005, row.N("cost_item"))) < row.N("cost_count") {
		return Deny("insufficient mythic strategy prerequisite materials")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, row.N("cost_item"), row.N("cost_count")); err != nil {
		return err
	}
	r.Set(Key(21122, id), 1)
	return nil
}
func (e *Engine) PloyMythLevelUp(r *storage.Role, id int64) error {
	lv := Get(r, Key(16122, id))
	if !e.ployMythUnlocked(r, id) || lv < 0 || e.ployMythLevel(id, lv+1) == nil {
		return Deny("mythic strategy upgrade unavailable")
	}
	if err := e.ployMythStageCheck(id, lv+1); err != nil {
		return err
	}
	cost := e.Config.Constants.N("MYTH_ACTIVATE_COST_NUM")
	if lv == 0 {
		fronts := 0
		for _, front := range e.Config.Tables["MythPloyFront"] {
			if front.N("myth_ploy") == id {
				fronts++
				if Get(r, Key(21122, front.N("tid"))) == 0 {
					return Deny("mythic strategy prerequisites incomplete")
				}
			}
		}
		if fronts != 6 {
			return Deny("mythic strategy prerequisite configuration incomplete")
		}
	} else {
		cost = e.ployMythLevel(id, lv).N("levelUpCost")
	}
	item := int64(123092)
	if e.ployMythType(id) == 2 {
		item = 123098
	}
	if cost < 0 || Get(r, Key(13005, item)) < cost {
		return Deny("insufficient mythic strategy fragments")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, item, cost); err != nil {
		return err
	}
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	p[id] = map[int64]int64{lv + 1: 1}
	e.ployProject(r, p)
	if Get(r, Key(20122, id)) == 0 {
		r.Set(Key(20122, id), 1)
	}
	return writePrivate(r, PloyKey, p)
}
func (e *Engine) PloyMythAuxiliary(r *storage.Role, id int64) error {
	lv, aux := Get(r, Key(16122, id)), Get(r, Key(20122, id))
	row := e.Config.Get("AuxiliaryPloyLevel", aux)
	if !e.ployMythUnlocked(r, id) || lv < 1 || row == nil || e.Config.Get("AuxiliaryPloyLevel", aux+1) == nil || lv < row.N("needMythLv") {
		return Deny("mythic auxiliary upgrade unavailable")
	}
	if err := e.ployMythStageCheck(id, lv); err != nil {
		return err
	}
	ids := e.Config.Get("mythAndAuxiliary", id).A("auxiliary")
	index := row.N("ployIndex")
	if index < 0 || index >= int64(len(ids)) || row.N("count") < 1 {
		return Deny("invalid mythic auxiliary configuration")
	}
	material := gameconfig.Number(ids[index])
	p, err := ployRead(r)
	if err != nil {
		return err
	}
	units := int64(0)
	for level, count := range p[material] {
		if level < 1 || level > 30 || count < 0 || count > 9007199254740991/(int64(1)<<(level-1)) {
			return Deny("invalid auxiliary material inventory")
		}
		n := count * (int64(1) << (level - 1))
		if units > 9007199254740991-n {
			return Deny("auxiliary material overflow")
		}
		units += n
	}
	if units < row.N("count") {
		return Deny("insufficient auxiliary strategy materials")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	// Preserve equivalent level-1 units. Never synthesize units from a tier.
	p[material] = map[int64]int64{1: units - row.N("count")}
	e.ployProject(r, p)
	r.Set(Key(20122, id), aux+1)
	return writePrivate(r, PloyKey, p)
}
func (e *Engine) PloyMythReset(r *storage.Role, id int64) (*Award, error) {
	lv := Get(r, Key(16122, id))
	row := e.ployMythLevel(id, lv)
	if !e.ployMythUnlocked(r, id) || lv <= 1 || row == nil {
		return nil, Deny("mythic strategy reset unavailable")
	}
	if err := e.ployMythStageCheck(id, 1); err != nil {
		return nil, err
	}
	refund := int64(0)
	for level := int64(1); level < lv; level++ {
		previous := e.ployMythLevel(id, level)
		if previous == nil || previous.N("levelUpCost") < 0 || refund > 9007199254740991-previous.N("levelUpCost") {
			return nil, Deny("invalid mythic reset refund")
		}
		refund += previous.N("levelUpCost")
	}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	if err := Spend(r, 101000, row.N("reset_cost")); err != nil {
		return nil, err
	}
	item := int64(123092)
	if e.ployMythType(id) == 2 {
		item = 123098
	}
	a := NewAward()
	if err := e.Grant(r, a, item, refund); err != nil {
		return nil, err
	}
	p, err := ployRead(r)
	if err != nil {
		return nil, err
	}
	p[id] = map[int64]int64{1: 1}
	e.ployProject(r, p)
	return a, writePrivate(r, PloyKey, p)
}

func (e *Engine) ployMythFrontEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, row := range e.Config.Tables["MythPloyFront"] {
		lv := Get(r, Key(21122, row.N("tid")))
		if lv <= 0 || Get(r, Key(16122, row.N("myth_ploy"))) > 0 {
			continue
		}
		if err := e.ployMythSkillCheck(row.A("skills")); err != nil {
			return err
		}
		for _, raw := range row.A("skills") {
			id := gameconfig.Number(raw)
			skill := e.Config.Get("Skill", id)
			v, err := e.SkillValue(id, lv)
			if err != nil {
				return err
			}
			if err := apply(skill.N("effect"), skill.N("effect_arg"), v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) PloyMythFrontTeam(r *storage.Role, team *battle.Team) error {
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	return e.ployMythFrontEffects(r, func(effect, arg, value int64) error {
		switch effect {
		case 6007:
			if arg != 126 && arg != 127 {
				return Deny("unsupported mythic strategy flat combat property")
			}
			team.Bonuses[arg] += value
		case 6008:
			if arg != 103 && arg != 104 && arg != 155 && arg != 156 {
				return Deny("unsupported mythic strategy combat property")
			}
			team.Bonuses[arg] += value
		}
		return nil
	})
}
