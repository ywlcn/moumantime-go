package gameplay

import "shiguang/pkg/storage"

func (e *Engine) JoyLifeHasEquipment(actor *storage.Role) (int64, error) {
	if Get(actor, 16180) == 816 || Get(actor, 16180) == 817 {
		return e.joyCivilClientCounter(actor, "HasEquipment")
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return 0, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || p.Period != start || p.Forge == nil {
		return 0, nil
	}
	for _, eq := range p.Forge.Equipped {
		if eq != nil && eq.EquipmentID > 0 {
			return 1, nil
		}
	}
	return 0, nil
}

func (e *Engine) JoyLifeDrawCount(actor *storage.Role) (int64, error) {
	if Get(actor, 16180) == 816 || Get(actor, 16180) == 817 {
		return e.joyCivilClientCounter(actor, "DrawCount")
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return 0, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || p.Period != start || p.Forge == nil {
		return 0, nil
	}
	return p.Forge.Draws, nil
}

// Used is incremented only by a committed energyUse mutation, never by client
// acknowledgements, restored energy, PVE luck rewards or equipment draws.
func (e *Engine) JoyLifeEnergyUsed(actor *storage.Role) (int64, error) {
	if Get(actor, 16180) == 816 || Get(actor, 16180) == 817 {
		return e.joyCivilClientCounter(actor, "EnergyUsed")
	}
	p, err := readPrivate[*JoyLifeEnergy](actor, "joy-life:energy:v1")
	if err != nil {
		return 0, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || p.Period != start {
		return 0, nil
	}
	return p.Used, nil
}
