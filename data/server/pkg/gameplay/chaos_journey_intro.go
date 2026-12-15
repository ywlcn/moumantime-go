package gameplay

import "shiguang/pkg/storage"

// The original common scroll records activityDt key35 for this activity only.
// A stale client acknowledgement must not clear an already viewed introduction.
func (e *Engine) ChaosJourneyIntroAck(r *storage.Role, id, value int64) error {
	if id != Key(35063, 818) || value < 0 || value > 1 || Get(r, Key(2004, 8022)) == 0 {
		return Deny("invalid chaos intro acknowledgement")
	}
	r.Set(id, Get(r, id) > 0 || value == 1)
	return nil
}
