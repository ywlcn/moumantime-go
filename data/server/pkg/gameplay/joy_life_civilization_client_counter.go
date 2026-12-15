package gameplay

import "shiguang/pkg/storage"

func (e *Engine) joyCivilClientCounter(r *storage.Role, kind string) (int64, error) {
	id := Get(r, 16180)
	if id != 816 && id != 817 {
		return 0, nil
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(id))
	if err != nil {
		return 0, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || p.Period != start || p.ActivityID != id || p.Kind != JoyLifeCivilizationKind(id) {
		return 0, nil
	}
	switch kind {
	case "EnergyUsed":
		v, er := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(id))
		if er != nil {
			return 0, er
		}
		if v == nil || v.Period != start {
			return 0, nil
		}
		return v.Used, nil
	case "DrawCount":
		if p.Forge != nil {
			return p.Forge.Draws, nil
		}
	case "HasEquipment":
		if p.Forge != nil {
			for _, eq := range p.Forge.Equipped {
				if eq != nil && eq.EquipmentID > 0 {
					return 1, nil
				}
			}
		}
	}
	return 0, nil
}
