package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) reconcileModulePlans(r *storage.Role, plans []gameconfig.ModuleUnlockPlan) bool {
	unlocked := false
	for _, p := range plans {
		if Get(r, p.UnlockKey) != 0 || !p.Known {
			continue
		}
		day := e.ServerOpenDay(r)
		dayReady := p.OpenDay == 0 || p.Early || day >= p.OpenDay || (day > 0 && p.OpenDay <= 30)
		if !dayReady {
			continue
		}
		ok := false
		var value int64
		switch p.Kind {
		case 11:
			value = Get(r, 5001)
		case 18:
			if e.Config.Get("Leader", Get(r, 5001)).N("leader_age")/100 >= p.Argument {
				value = 1
			}
		case 31:
			if Get(r, Key(1012, p.Argument)) > 0 {
				value = 1
			}
		case 53:
			if Get(r, Key(2004, p.Argument)) > 0 {
				value = 1
			}
		default:
			// Unsupported, complex and stateful conditions retain Check's exact
			// error and fallback behavior; no role result is memoized.
			pass, err := e.Check(r, p.Condition, 0)
			ok = err == nil && pass
		}
		if p.Kind == 11 || p.Kind == 18 || p.Kind == 31 || p.Kind == 53 {
			ok = value >= p.Target
		}
		if ok {
			r.Set(p.UnlockKey, 1)
			r.Set(p.StampKey, e.Sec())
			unlocked = true
		}
	}
	return unlocked
}
