package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) treasureHasMatchingSpecial(item TreasureInfo, giant int64) bool {
	for _, p := range item.SpecialEffectMap {
		if e.Config.Get("TreasureEffectItem", p.SpecialEffectID).N("giantId") == giant {
			return true
		}
	}
	return false
}

// Attach only actual worn-instance effects to actual combat giants. FightEffect
// IDs remain distinct from FightSkill IDs and survive report/snapshot JSON.
func (e *Engine) TreasureCombatExtras(r *storage.Role, team *battle.Team) error {
	s, err := treasureRead(r)
	if err != nil {
		return err
	}
	for i := range team.Giants {
		g := &team.Giants[i]
		g.ExtraEffects = nil
		item, ok := s.Items[Get(r, Key(40022, g.Tid))]
		if !ok {
			continue
		}
		if item.GiantID != g.Tid {
			return Deny("inconsistent treasure wearer")
		}
		if !e.treasureSupported(item) {
			return Deny("unsupported treasure combat effect")
		}
		star := e.treasureStar(e.Config.Get("Treasure", item.Tid).N("quality"), item.Star)
		if star == nil || star.N("effectLevel") < 1 {
			return Deny("invalid treasure effect level")
		}
		for _, p := range item.SpecialEffectMap {
			row := e.Config.Get("TreasureEffectItem", p.SpecialEffectID)
			if row.N("giantId") > 0 && row.N("giantId") != g.Tid {
				continue
			}
			if row.N("soldier_type") > 0 && row.N("soldier_type") != e.Config.Get("Giant", g.Tid).N("soldier_type") {
				continue
			}
			for _, raw := range row.A("fight_extra_effects") {
				g.ExtraEffects = append(g.ExtraEffects, battle.ExtraEffect{EffectTid: gameconfig.Number(raw), Lv: star.N("effectLevel")})
			}
		}
	}
	return nil
}
