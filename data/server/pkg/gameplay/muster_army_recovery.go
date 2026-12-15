package gameplay

import "shiguang/pkg/storage"

// MusterArmyRecoverItem settles the same clock as enter without initializing a
// new activity or granting its initial energy through the generic item route.
func (e *Engine) MusterArmyRecoverItem(r *storage.Role) error {
	if _, err := e.genericDefinition(r, MusterArmyActivityID); err != nil {
		return err
	}
	if !e.activityOpen() {
		return Deny("muster closed")
	}
	st, err := e.musterState(r, false)
	if err != nil {
		return err
	}
	if !st.Initialized || len(st.Maps) != 3 {
		return Deny("muster not entered")
	}
	st, err = e.musterState(r, true)
	if err != nil {
		return err
	}
	return e.saveMuster(r, st)
}
