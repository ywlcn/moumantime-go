package gameplay

import "shiguang/pkg/storage"

func (e *Engine) SixCampVariantDisplayAck(actor *storage.Role, activity, id, value int64) error {
	p, ok := SixCampVariant(activity)
	if !ok || Get(actor, Key(2004, p.Module)) == 0 {
		return Deny("variant display locked")
	}
	st, err := e.sixCampVariantPlayer(actor, activity)
	if err != nil {
		return err
	}
	switch id {
	case 2147:
		if st.SyncCD == 0 || value < 0 || value > st.SyncCD {
			return Deny("variant cooldown acknowledgement invalid")
		}
		return nil
	case 56147:
		if p.Map != 3 || value < 0 || value > 5 {
			return Deny("variant story acknowledgement invalid")
		}
	case 57147:
		if p.Map != 3 || value != st.Period*1000 {
			return Deny("variant story period invalid")
		}
	case 58147:
		if p.Map != 3 || value < 0 || value > 1 {
			return Deny("variant altar acknowledgement invalid")
		}
	case Key(63147, activity), 76147:
		if !st.Entered || value < 0 || value > 1 {
			return Deny("variant guide acknowledgement invalid")
		}
	default:
		return Deny("variant display key not writable")
	}
	prefs, err := readPrivate[map[int64]int64](actor, sixCampVariantKey(activity, "display"))
	if err != nil {
		return err
	}
	if prefs == nil || prefs[0] != st.Period {
		prefs = map[int64]int64{}
	}
	prefs[0] = st.Period
	prefs[id] = value
	return writePrivate(actor, sixCampVariantKey(activity, "display"), prefs)
}
