package gameplay

import "shiguang/pkg/storage"

// The inventory timer requests recovery independently of the selected activity.
// Require an existing current-period civilization; recovery must not enter it.
func (e *Engine) JoyLifeCivilizationRecoverItem(r *storage.Role) error {
	return e.joyCivilRecoverItem(r, JoyLifeCivilizationActivityID)
}
func (e *Engine) JoyLifeSkyRepairRecoverItem(r *storage.Role) error {
	// The original homepage polls before entry. Acknowledge the timer without
	// creating participation or granting the initial energy balance.
	if !e.JoyLifePublished(r) {
		return Deny("sky recovery locked")
	}
	start, end, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if err != nil {
		return err
	}
	if p == nil || p.Period != start || e.Sec() >= end {
		r.Set(Key(4005, 177109), e.Sec())
		return nil
	}
	return e.joyCivilRecoverItem(r, 817)
}
func (e *Engine) joyCivilRecoverItem(r *storage.Role, id int64) error {
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return err
	}
	v, err := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(p.ActivityID))
	if err != nil {
		return err
	}
	if v == nil || v.Period != p.Period {
		return Deny("civilization energy not initialized")
	}
	_, err = e.joyCivilEnergy(r, p)
	return err
}
