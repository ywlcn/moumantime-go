package gameplay

import (
	"shiguang/pkg/storage"
	"time"
)

// Display-day reads use an actual participant and cap passive accrual at close.
func (e *Engine) joySkyDisplayCommand(r *storage.Role, op string, period, end int64) (any, error) {
	if !e.JoyLifePublished(r) {
		return nil, Deny("sky repair locked")
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != period || p.ActivityID != 817 || p.Kind != 274 {
		return nil, Deny("no current sky repair participation")
	}
	switch op {
	case "getUserDataForEnterActivity", "startMeditate", "getChangeData", "enterSecondMenu", "leaveSecondMenu":
	default:
		return nil, Deny("sky repair display only")
	}
	cut := *e
	cut.Now = func() time.Time { return time.Unix(end, 0) }
	if err = cut.joyCivilSettle(p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, joyCivilKey(817), p); err != nil {
		return nil, err
	}
	if op == "getUserDataForEnterActivity" {
		if err = writePrivate(r, "joy-life:civilization:selected", int64(817)); err != nil {
			return nil, err
		}
		r.Set(16180, 817)
	} else {
		selected, er := readPrivate[int64](r, "joy-life:civilization:selected")
		if er != nil {
			return nil, er
		}
		if selected != 817 || Get(r, 16180) != 817 {
			return nil, Deny("sky repair not current")
		}
	}
	switch op {
	case "getUserDataForEnterActivity":
		return e.JoyLifeSkyUserSnapshot(r)
	case "startMeditate":
		return e.joyCivilChange(p), nil
	case "getChangeData":
		return map[string]any{"changeData": e.joyCivilChange(p)}, nil
	case "enterSecondMenu":
		if !p.InMenu {
			p.InMenu = true
			p.MenuEnteredMS = e.joyLifeNowMS()
		}
		if err = writePrivate(r, joyCivilKey(817), p); err != nil {
			return nil, err
		}
		return map[string]any{"enteredTime": p.MenuEnteredMS}, nil
	default:
		if !p.InMenu {
			return nil, Deny("sky repair menu not open")
		}
		p.InMenu = false
		p.MenuLeftMS = e.joyLifeNowMS()
		if err = writePrivate(r, joyCivilKey(817), p); err != nil {
			return nil, err
		}
		return map[string]any{"leftTime": p.MenuLeftMS}, nil
	}
}
