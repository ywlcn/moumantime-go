package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// A completed and claimed personal event advances the persisted level counter.
// The newly reached level owns the reward, matching EventLvUpView.setData.
func (e *Engine) WarPersonalProgress(r *storage.Role, award *Award) error {
	level := max(int64(1), Get(r, 22043))
	count := Get(r, 17043) + 1
	for {
		current, next := e.Config.Get("GrabLv", level), e.Config.Get("GrabLv", level+1)
		if current == nil {
			return Deny("personal level missing")
		}
		if next == nil {
			count = min(count, current.N("count"))
			break
		}
		threshold := current.N("count")
		if threshold <= 0 {
			return Deny("personal level threshold missing")
		}
		if count < threshold {
			break
		}
		if len(next.A("award")) != len(next.A("award_count")) {
			return Deny("personal level award invalid")
		}
		for i, item := range next.A("award") {
			if err := e.Grant(r, award, gameconfig.Number(item), gameconfig.Number(next.A("award_count")[i])); err != nil {
				return err
			}
		}
		count -= threshold
		level++
	}
	r.Set(22043, level)
	r.Set(17043, count)
	return nil
}
