package gameplay

import "shiguang/pkg/storage"

// SkyBattleIntroAck persists only the exact activity's display acknowledgement.
// Monotonic local display state does not authorize participation or grant assets.
func (e *Engine) SkyBattleIntroAck(r *storage.Role, id, value int64) error {
	if id != Key(35063, SkyBattleActivityID) || value < 0 || value > 1 || !e.SkyBattlePublished(r) {
		return Deny("invalid sky intro acknowledgement")
	}
	r.Set(id, Get(r, id) > 0 || value == 1)
	return nil
}
