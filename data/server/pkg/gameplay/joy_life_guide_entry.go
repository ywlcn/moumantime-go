package gameplay

import "shiguang/pkg/storage"

// Original condition 1003 is JoyLifeDt.act_in_progress. Use the acknowledged
// current-period entry behind that display flag, not a forgeable raw attribute.
func (e *Engine) JoyLifeGuideEntry(actor *storage.Role) (int64, error) {
	if !e.JoyLifePublished(actor) {
		return 0, nil
	}
	start, _, _ := e.activityPeriod()
	seen, err := readPrivate[int64](actor, "joy-life:ui-entered-period")
	if err != nil {
		return 0, err
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return 0, err
	}
	if seen != start || p == nil || p.Period != start {
		return 0, nil
	}
	return 1, nil
}
