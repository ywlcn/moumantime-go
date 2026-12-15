package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const miniGameRecoveryKey = "mini-game:energy-anchor:v1"

// Inventory recovery is independent of the currently selected activity and its
// weekly combat window. First initialization starts a clock, not a free refill.
func (e *Engine) MiniGameRecoverItem(r *storage.Role) error {
	const id int64 = 129004
	const safe int64 = 9007199254740991
	if Get(r, Key(2004, 5204)) == 0 && Get(r, Key(2004, 8031)) == 0 {
		return Deny("mini games locked")
	}
	row := e.Config.Get("Item", id)
	p := row.A("effect_param")
	if row.N("effect") != 11 || len(p) != 4 {
		return Deny("mini game recovery configuration unavailable")
	}
	interval, cap, step := gameconfig.Number(p[0]), gameconfig.Number(p[1]), gameconfig.Number(p[3])
	if n := Get(r, Key(14005, id)); n > 0 {
		interval = n
	}
	if n := Get(r, Key(5005, id)); n > 0 {
		cap = n
	}
	if interval <= 0 || interval > safe || cap <= 0 || cap > safe || step <= 0 || step > safe {
		return Deny("invalid mini game recovery parameters")
	}
	now, count := e.Sec(), Get(r, Key(13005, id))
	if now <= 0 || now > safe || count < 0 || count > safe {
		return Deny("invalid mini game recovery state")
	}
	anchor, err := readPrivate[int64](r, miniGameRecoveryKey)
	if err != nil {
		return err
	}
	if anchor == 0 {
		anchor = Get(r, Key(4005, id))
		if anchor == 0 {
			anchor = now
		}
	}
	if anchor < 0 || anchor > safe {
		return Deny("invalid mini game recovery anchor")
	}
	if now >= anchor {
		if count >= cap {
			anchor = now
		} else if cycles := (now - anchor) / interval; cycles > 0 {
			// Bound multiplication by the remaining capacity before multiplying.
			missing := cap - count
			amount := missing
			if cycles <= missing/step {
				amount = cycles * step
			}
			if err = e.Grant(r, NewAward(), id, amount); err != nil {
				return err
			}
			anchor += cycles * interval
		}
	}
	r.Set(Key(4005, id), anchor)
	return writePrivate(r, miniGameRecoveryKey, anchor)
}
