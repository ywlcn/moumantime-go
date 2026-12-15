package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// LocalEvergrandeRecoverItem shares the item clock with real business spending.
// A first recovery request starts a clock; only activity entry grants initial energy.
func (e *Engine) LocalEvergrandeRecoverItem(r *storage.Role) error {
	const id int64 = 156102
	const safe int64 = 9007199254740991
	if Get(r, Key(2004, 6000)) == 0 {
		return Deny("evergrande locked")
	}
	row := e.Config.Get("Item", id)
	p := row.A("effect_param")
	if row.N("effect") != 11 || len(p) != 4 {
		return Deny("evergrande recovery configuration unavailable")
	}
	interval, cap, step := gameconfig.Number(p[0]), gameconfig.Number(p[1]), gameconfig.Number(p[3])
	if interval <= 0 || cap <= 0 || step <= 0 || interval > safe || cap > safe || step > safe {
		return Deny("invalid evergrande recovery parameters")
	}
	now, count, anchor := e.Sec(), Get(r, Key(13005, id)), Get(r, Key(4005, id))
	if now <= 0 || now > safe || count < 0 || count > safe || anchor < 0 || anchor > safe {
		return Deny("invalid evergrande recovery state")
	}
	if anchor == 0 || count >= cap {
		anchor = now
	} else if now >= anchor {
		if cycles := (now - anchor) / interval; cycles > 0 {
			missing := cap - count
			amount := missing
			if cycles <= missing/step {
				amount = cycles * step
			}
			r.Set(Key(13005, id), count+amount)
			anchor += cycles * interval
		}
	}
	r.Set(Key(4005, id), anchor)
	return nil
}
