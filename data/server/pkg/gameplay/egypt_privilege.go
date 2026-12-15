package gameplay

import "shiguang/pkg/storage"

func (e *Engine) TryEgyptPrivilege(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	if Get(r, 40113) > 0 {
		return nil
	}
	if e.egyptMissionAutoActive(r, 4) {
		return Deny("Egypt privilege already active")
	}
	duration := e.Config.Constants.N("EGYPT_CARD_TRY_TIME")
	if duration <= 0 || e.Config.Get("LimitTimePrivilege", 4) == nil {
		return Deny("Egypt privilege trial unavailable")
	}
	r.Set(40113, true)
	r.Set(Key(1096, 4), e.Sec()+duration)
	return e.EgyptSync(r)
}
