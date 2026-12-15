package gameplay

import "shiguang/pkg/storage"

// Only display acknowledgements and client-side equipment filters are writable.
// These keys do not modify owned equipment, power, counters or rewards.
func (e *Engine) JoyLifeUISetting(actor *storage.Role, id, value int64) error {
	if !e.JoyLifePublished(actor) {
		return Deny("joy life settings locked")
	}
	base, tid := id%100000, id/100000
	switch base {
	case 33180:
		return e.JoyLifeSkyEntryAck(actor, id, value)
	case 28180:
		return e.JoyLifeCivilEntryAck(actor, id, value)
	case 22180, 23180:
		return e.JoyLifeCursorSetting(actor, id, value)
	case 16180, 18180:
		return e.JoyLifeActivityUISetting(actor, id, value)
	case 20180:
		if id != 20180 || value < 0 || value > 1 {
			return Deny("invalid joy life equipment acknowledgement")
		}
		worn, err := e.JoyLifeHasEquipment(actor)
		if err != nil {
			return err
		}
		if value > worn {
			return Deny("no actual joy life equipped state")
		}
		actor.Set(id, worn == 1)
	case 19180, 7180:
		if id != base || value < 0 {
			return Deny("invalid joy life energy count acknowledgement")
		}
		count, err := e.JoyLifeEnergyUsed(actor)
		if base == 7180 {
			count, err = e.JoyLifeDrawCount(actor)
		}
		if err != nil {
			return err
		}
		if value > count {
			return Deny("unearned joy life energy count")
		}
		actor.Set(id, count)
	case 9180, 21180:
		start, _, _ := e.activityPeriod()
		if tid != start*1000 || value != 1 {
			return Deny("invalid joy life current introduction acknowledgement")
		}
		actor.Set(id, true)
	case 2180, 3180:
		if e.Config == nil || e.Config.Get("JoyLifeAttr", tid) == nil {
			return Deny("unknown joy life filter attribute")
		}
		if base == 2180 {
			if value != 0 && value != 1 {
				return Deny("invalid joy life filter switch")
			}
			actor.Set(id, value == 1)
		} else {
			if value < 0 || value > 999 {
				return Deny("invalid joy life filter percent")
			}
			actor.Set(id, value)
		}
	default:
		return Deny("joy life setting not client writable")
	}
	return nil
}
