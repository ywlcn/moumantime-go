package gameplay

import "shiguang/pkg/storage"

// TileMergeResultPop writes only the activity ID after showing its first-game
// dialogue. This is presentation state, never a score or reward entitlement.
func (e *Engine) CastSwordUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, CastSwordActivityID); err != nil {
		return err
	}
	if id != 1331 || value != CastSwordActivityID {
		return Deny("invalid sword first result marker")
	}
	r.Set(id, value)
	return nil
}
