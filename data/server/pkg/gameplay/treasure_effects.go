package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// FightEffect ids cannot be passed as FightSkill ids. Until the battle runtime
// has that path, wearing such an instance refuses instead of dropping its skill.
func (e *Engine) treasureSupported(t TreasureInfo) bool {
	for _, p := range t.SpecialEffectMap {
		for _, raw := range e.Config.Get("TreasureEffectItem", p.SpecialEffectID).A("fight_extra_effects") {
			if !battle.SupportsTreasureExtra(e.Config, gameconfig.Number(raw)) {
				return false
			}
		}
	}
	return true
}

// Permanent collection power and the power of currently equipped instances.
// Recomputed from durable state so relogin and daily reset cannot stack it.
func (e *Engine) TreasurePower(r *storage.Role) (int64, error) {
	var power int64
	err := e.TreasureEffects(r, func(effect, arg, value int64) error {
		if effect == 6200 || effect == 6201 {
			if value < 0 || power > 9007199254740991-value {
				return Deny("treasure power overflow")
			}
			power += value
		}
		return nil
	})
	return power, err
}

func (e *Engine) TreasureEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	items, err := e.TreasureSnapshot(r)
	if err != nil {
		return err
	}
	skill := func(id, lv, giant int64) error {
		row := e.Config.Get("Skill", id)
		if row == nil {
			return Deny("unknown treasure skill")
		}
		v, err := e.SkillValue(id, lv)
		if err != nil {
			return err
		}
		arg := row.N("effect_arg")
		if e.Config.Get("Effect", row.N("effect")).N("range") == 9999 {
			arg = giant
		}
		return apply(row.N("effect"), arg, v)
	}
	for _, t := range items {
		if t.GiantID == 0 {
			continue
		}
		if !e.treasureSupported(t) {
			return Deny("treasure combat effect not supported")
		}
		if Get(r, Key(40022, t.GiantID)) != t.ID {
			return Deny("inconsistent treasure wearer")
		}
		row := e.Config.Get("Treasure", t.Tid)
		star := e.treasureStar(row.N("quality"), t.Star)
		if star == nil {
			return Deny("invalid treasure star")
		}
		for _, raw := range row.A("star_skills") {
			if err := skill(gameconfig.Number(raw), t.Star+1, t.GiantID); err != nil {
				return err
			}
		}
		if err := apply(6200, t.GiantID, star.N("score")); err != nil {
			return err
		}
		for slot, p := range t.PropMap {
			sr := e.treasureSlot(t, slot)
			if sr == nil || t.Star < sr.N("unlock_star") || p.EffectID == 0 {
				continue
			}
			prop := e.Config.Get("TreasurePropItem", p.EffectID)
			if prop == nil {
				return Deny("unknown treasure property")
			}
			if err := apply(prop.N("effect"), t.GiantID, p.Value); err != nil {
				return err
			}
		}
		for _, p := range t.SpecialEffectMap {
			effect := e.Config.Get("TreasureEffectItem", p.SpecialEffectID)
			if effect.N("giantId") > 0 && effect.N("giantId") != t.GiantID {
				continue
			}
			if effect.N("soldier_type") > 0 && effect.N("soldier_type") != e.Config.Get("Giant", t.GiantID).N("soldier_type") {
				continue
			}
			if id := effect.N("effect"); id > 0 {
				if err := skill(id, star.N("effectLevel"), t.GiantID); err != nil {
					return err
				}
			}
		}
	}
	for _, v := range e.Config.Tables["TreasureCombineLv"] {
		lv := Get(r, Key(14143, v.N("combine")))
		if lv <= 0 || v.N("lv") != lv {
			continue
		}
		if err := apply(6201, 0, v.N("power")); err != nil {
			return err
		}
		for _, raw := range v.A("level_skills") {
			if err := skill(gameconfig.Number(raw), lv, 0); err != nil {
				return err
			}
		}
	}
	return nil
}
