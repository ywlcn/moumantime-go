package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) runeTotems(b RuneBoxInfo) []int64 {
	if !e.Config.Get("RuneBox", b.Tid).B("totem") {
		return []int64{1, 2, 3, 4}
	}
	if b.Totem > 0 {
		return []int64{b.Totem}
	}
	return []int64{}
}

// Exact client runeUtil base properties plus box resonance. Every effect is
// reconstructed from instances and confirmed previews; no login stacking.
func (e *Engine) RuneEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	for _, b := range d.Boxes {
		colors := e.runeTotems(b)
		var active int64
		for _, s := range d.Stones {
			if s.Box != b.Tid {
				continue
			}
			for _, p := range s.PropList {
				piece := e.Config.Get("RuneStonePiece", p.Tid)
				if !runeContains(colors, piece.N("soldier_type")) {
					continue
				}
				effect := piece.N("effect")
				if effect != 1013 && effect != 1113 {
					return Deny("unsupported rune property effect")
				}
				if err := apply(effect, piece.N("soldier_type"), p.Value); err != nil {
					return err
				}
				active++
			}
		}
		box := e.Config.Get("RuneBox", b.Tid)
		row := e.runeTiles(b.Tid, len(b.Unlocks))
		if box == nil || row == nil || len(box.A("effect")) != 2 || len(row.A("effect_value")) != 2 || gameconfig.Number(box.A("effect")[0]) != 6008 || gameconfig.Number(box.A("effect")[1]) != 6006 {
			return Deny("unsupported rune box resonance")
		}
		for _, arg := range []int64{103, 104} {
			if err := apply(6008, arg, active*gameconfig.Number(row.A("effect_value")[0])); err != nil {
				return err
			}
		}
		if err := apply(6006, 0, gameconfig.Number(row.A("effect_value")[1])); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) RuneTeam(r *storage.Role, team *battle.Team) error {
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	return e.RuneEffects(r, func(effect, arg, value int64) error {
		switch effect {
		case 6008:
			team.Bonuses[arg] += value
		case 6006:
			team.Leadership += value
		case 1013, 1113:
		default:
			return Deny("unsupported rune combat effect")
		}
		return nil
	})
}
