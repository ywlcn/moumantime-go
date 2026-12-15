package gameplay

import "shiguang/pkg/storage"

// UnlockBuildSeat persists the same condition-gated flag consumed by BuildDt.
func (e *Engine) UnlockBuildSeat(r *storage.Role, id int64) error {
	seat := e.Config.Get("BuildSeat", id)
	if seat == nil {
		return Deny("unknown building seat")
	}
	if Get(r, Key(3020, seat.N("build"))) == 0 {
		return Deny("building locked")
	}
	if Get(r, Key(11020, id)) != 0 {
		return nil
	}
	if err := e.Require(r, seat["unlock_con"], 0); err != nil {
		return err
	}
	r.Set(Key(11020, id), 1)
	return nil
}
