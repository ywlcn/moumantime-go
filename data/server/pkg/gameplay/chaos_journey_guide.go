package gameplay

import "shiguang/pkg/storage"

// Original Con1049 calls isExploreOpen: stage 2 and the daily exploration window.
// Published 818 settings use OPEN_TIME_1=0 and END_TIME_1=24, so the daily
// window is the entire day; activity stage and the actual 8022 unlock remain.
func (e *Engine) ChaosJourneyGuide(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 8022)) == 0 {
		return 0, nil
	}
	begin, end, _ := e.activityPeriod()
	now := e.Sec()
	if now >= begin+86400 && now < end {
		return 1, nil
	}
	return 0, nil
}
