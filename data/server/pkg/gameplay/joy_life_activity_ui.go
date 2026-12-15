package gameplay

import "shiguang/pkg/storage"

// This is an acknowledged UI transition, not activity eligibility or an award.
func (e *Engine) JoyLifeActivityUISetting(actor *storage.Role, id, value int64) error {
	if !e.JoyLifePublished(actor) {
		return Deny("joy life activity UI locked")
	}
	start, end, _ := e.activityPeriod()
	switch id {
	case 16180:
		if value != 814 && value != 816 && value != 817 {
			return Deny("joy life selected activity mismatch")
		}
		actor.Set(id, value)
	case 18180:
		if value < 0 || value > 1 {
			return Deny("invalid joy life entry acknowledgement")
		}
		seen, err := readPrivate[int64](actor, "joy-life:ui-entered-period")
		if err != nil {
			return err
		}
		if value == 1 {
			p, er := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
			if er != nil {
				return er
			}
			if p == nil || p.Period != start || e.Sec() >= end {
				return Deny("joy life current active entry required")
			}
			seen = start
			if er = writePrivate(actor, "joy-life:ui-entered-period", seen); er != nil {
				return er
			}
		}
		// A delayed reset from detailChange cannot clear an already acknowledged entry.
		actor.Set(id, seen == start)
	default:
		return Deny("unsupported joy life activity UI key")
	}
	return nil
}

func (e *Engine) JoyLifeActivityUIProject(actor *storage.Role) error {
	start, _, _ := e.activityPeriod()
	seen, err := readPrivate[int64](actor, "joy-life:ui-entered-period")
	if err != nil {
		return err
	}
	actor.Set(16180, int64(814))
	actor.Set(18180, seen == start)
	return nil
}

// Civil activity entry is an acknowledgement of actual current participation.
func (e *Engine) JoyLifeCivilEntryAck(r *storage.Role, id, value int64) error {
	if !e.JoyLifePublished(r) || id != 28180 || value < 0 || value > 1 {
		return Deny("invalid civilization entry acknowledgement")
	}
	start, end, _ := e.activityPeriod()
	seen, err := readPrivate[int64](r, "joy-civil:ui-entered-period")
	if err != nil {
		return err
	}
	if value == 1 {
		p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
		if err != nil {
			return err
		}
		if p == nil || p.Period != start || p.ActivityID != 816 || p.Kind != 263 || Get(r, 16180) != 816 || e.Sec() >= end {
			return Deny("current civilization participation required")
		}
		seen = start
		if err = writePrivate(r, "joy-civil:ui-entered-period", seen); err != nil {
			return err
		}
	}
	r.Set(id, seen == start)
	return nil
}
func (e *Engine) joyCivilEntryProject(r *storage.Role) error {
	start, _, _ := e.activityPeriod()
	seen, err := readPrivate[int64](r, "joy-civil:ui-entered-period")
	if err != nil {
		return err
	}
	r.Set(28180, seen == start)
	return nil
}

// Civil activity entry is an acknowledgement of actual current participation.
func (e *Engine) JoyLifeSkyEntryAck(r *storage.Role, id, value int64) error {
	if !e.JoyLifePublished(r) || id != 33180 || value < 0 || value > 1 {
		return Deny("invalid civilization entry acknowledgement")
	}
	start, end, _ := e.activityPeriod()
	seen, err := readPrivate[int64](r, "joy-sky:ui-entered-period")
	if err != nil {
		return err
	}
	if value == 1 {
		p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
		if err != nil {
			return err
		}
		if p == nil || p.Period != start || p.ActivityID != 817 || p.Kind != 274 || Get(r, 16180) != 817 || e.Sec() >= end {
			return Deny("current civilization participation required")
		}
		seen = start
		if err = writePrivate(r, "joy-sky:ui-entered-period", seen); err != nil {
			return err
		}
	}
	r.Set(id, seen == start)
	return nil
}
func (e *Engine) joySkyEntryProject(r *storage.Role) error {
	start, _, _ := e.activityPeriod()
	seen, err := readPrivate[int64](r, "joy-sky:ui-entered-period")
	if err != nil {
		return err
	}
	r.Set(33180, seen == start)
	return nil
}
