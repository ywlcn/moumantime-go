package gameplay

import (
	"fmt"
	"maps"
	"math/big"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Scope the existing holy skill builder to the selected owned pet. This
// private projection never changes the player's ordinary formation and does
// not borrow other members' pets, star levels, or unselected holy bonuses.
func (e *Engine) teamPveHolyCombat(owner *storage.Role, id int64, out *battle.Team) error {
	if _, err := e.holyPet(owner, id, true); err != nil {
		return err
	}
	if _, _, err := e.holyCount(owner, id); err != nil {
		return err
	}
	r := *owner
	r.Attributes = maps.Clone(owner.Attributes)
	for _, slot := range e.Config.Tables["PetSlot"] {
		r.Set(Key(13071, slot.N("tid")), 0)
	}
	for _, pet := range e.Config.Tables["Pet"] {
		if !pet.B("holy") || pet.N("tid") == id {
			continue
		}
		r.Set(Key(1071, pet.N("tid")), 0)
		for _, star := range e.holyStars(pet.N("tid")) {
			r.Set(Key(46071, star.N("tid")), 0)
		}
	}
	r.Set(Key(13071, 1), id)
	return e.PetHolyTeam(&r, out)
}

func (e *Engine) teamPveMythCombat(owner *storage.Role, id, level int64, out *battle.Team) error {
	if !e.ployMythUnlocked(owner, id) || e.ployMythType(id) != 1 || Get(owner, Key(16122, id)) < level {
		return Deny("owned combat mythic strategy unavailable")
	}
	row := e.ployMythLevel(id, level)
	if row == nil || len(row.A("fightLv")) != 3 || len(row.A("effectLv")) != 3 {
		return Deny("mythic battle level configuration missing")
	}
	for index, raw := range row.A("fightLv") {
		var selected gameconfig.Row
		for _, skill := range e.Config.Tables["MythSkillEffect"] {
			if skill.N("ploy") == id && skill.N("skill_index") == int64(index) && skill.N("skill_lv") == gameconfig.Number(raw) {
				selected = skill
				break
			}
		}
		if selected == nil || selected.N("skill_real_lv") < 1 || e.Config.Get("FightSkill", selected.N("fight_skill")) == nil {
			return Deny("mythic combat skill mapping missing")
		}
		// These probability-zero strategy skills are installed at battle start,
		// matching ordinary selected strategies; their attached buffs drive
		// subsequent phases. Explicit local scheduling, not native timing.
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: selected.N("fight_skill"), Level: selected.N("skill_real_lv"), Passive: true})
	}
	for index, raw := range row.A("effectLv") {
		lv := gameconfig.Number(raw)
		if lv == 0 {
			continue
		}
		for _, rawID := range e.Config.Constants.A(fmt.Sprintf("MYTH_GENERAL_SKILL_%d", 2*index+1)) {
			skillID := gameconfig.Number(rawID)
			skill := e.Config.Get("Skill", skillID)
			if skill == nil {
				return Deny("mythic property missing")
			}
			value, err := e.SkillValue(skillID, lv)
			if err != nil {
				return err
			}
			if skill.N("effect") == 6008 {
				out.Bonuses[skill.N("effect_arg")] += value
				continue
			}
			effect := e.Config.Get("Effect", skill.N("effect"))
			if effect.N("prop") != 104 && effect.N("prop") != 105 {
				return Deny("mythic property consumer unavailable")
			}
			for i := range out.Giants {
				g := &out.Giants[i]
				if effect.N("code_range") == 114 && e.Config.Get("Giant", g.Tid).N("soldier_type") != skill.N("effect_arg") {
					continue
				}
				if effect.N("code_range") != 111 && effect.N("code_range") != 114 {
					return Deny("mythic property range unsupported")
				}
				base := g.Attack
				if effect.N("prop") == 105 {
					base = g.HP
				}
				// Local team aura scales the already suppressed actual formation.
				v := new(big.Int).Mul(big.NewInt(base), big.NewInt(1000+value))
				v.Quo(v, big.NewInt(1000))
				if !v.IsInt64() || v.Int64() < 1 || v.Int64() > 1e15 {
					return Deny("mythic team property exceeds combat limit")
				}
				if effect.N("prop") == 104 {
					out.Attack += v.Int64() - base
					g.Attack = v.Int64()
				} else {
					out.HP += v.Int64() - base
					g.HP = v.Int64()
					g.MaxHP = g.HP
				}
			}
		}
	}
	return nil
}
