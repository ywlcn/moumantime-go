package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) InventEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 6400)) == 0 {
		return nil
	}
	// Validate the exact slot->owned-instance relation before applying anything.
	if _, err := e.PublicInventInfo(r); err != nil {
		return err
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return err
	}
	for _, kind := range e.Config.Tables["InventType"] {
		n := e.inventBookCount(r, kind.N("tid"))
		if n > 0 {
			if len(kind.A("effect")) != len(kind.A("effect_param")) || len(kind.A("effect")) != len(kind.A("effect_value")) {
				return Deny("invalid invention book effects")
			}
			for i, raw := range kind.A("effect") {
				if err = apply(gameconfig.Number(raw), gameconfig.Number(kind.A("effect_param")[i]), gameconfig.Number(kind.A("effect_value")[i])*n); err != nil {
					return err
				}
			}
		}
		milestones := []gameconfig.Row{}
		for _, row := range e.Config.Tables["InventBookMilestone"] {
			if row.N("type") == kind.N("tid") {
				milestones = append(milestones, row)
			}
		}
		sort.Slice(milestones, func(i, j int) bool { return milestones[i].N("need_count") < milestones[j].N("need_count") })
		var last gameconfig.Row
		for _, row := range milestones {
			if Get(r, Key(12333, row.N("tid"))) == 0 {
				break
			}
			if n < row.N("need_count") {
				return Deny("invalid persisted invention milestone")
			}
			last = row
		}
		if last != nil {
			if err = apply(last.N("effect"), last.N("effect_param"), last.N("effect_value")); err != nil {
				return err
			}
		}
		for _, slot := range e.Config.Tables["InventSlot"] {
			id := Get(r, Key(7333, kind.N("tid")*100+slot.N("tid")))
			if id == 0 {
				continue
			}
			v := records[id]
			for _, prop := range v.PropList {
				row := e.Config.Get("InventProp", prop.Prop)
				if row == nil {
					return Deny("unknown invention property")
				}
				if err = apply(row.N("effect"), row.N("effect_param"), prop.Value); err != nil {
					return err
				}
			}
			if v.EffectID != 0 {
				row := e.Config.Get("InventEffect", v.EffectID)
				if row == nil {
					return Deny("unknown invention effect")
				}
				if err = apply(row.N("effect"), row.N("effect_param"), row.N("effect_value")); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) InventPower(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 6400)) == 0 {
		return 0, nil
	}
	raw, err := e.PublicInventInfo(r)
	if err != nil {
		return 0, err
	}
	var power int64
	for _, item := range raw.(map[string]any)["slotList"].([]any) {
		v, ok := item.(map[string]any)["invent"].(InventPublic)
		if ok {
			if v.Power < 0 || power > 9007199254740991-v.Power {
				return 0, Deny("invention power overflow")
			}
			power += v.Power
		}
	}
	return power, nil
}

func (e *Engine) InventTeam(r *storage.Role, team *battle.Team) error {
	if team.Bonuses == nil {
		team.Bonuses = map[int64]int64{}
	}
	if team.EnemyBonuses == nil {
		team.EnemyBonuses = map[int64]int64{}
	}
	return e.InventEffects(r, func(effect, arg, value int64) error {
		switch effect {
		case 6008:
			team.Bonuses[arg] += value
		case 6010:
			team.EnemyBonuses[arg] += value
		}
		return nil
	})
}
