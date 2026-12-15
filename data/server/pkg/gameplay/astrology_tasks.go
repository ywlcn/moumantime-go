package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func astrologyTaskKey(kind int64) int64 {
	switch kind {
	case 344:
		return 5321
	case 346:
		return 7321
	case 356:
		return 16321
	case 357:
		return 17321
	case 358:
		return 18321
	case 359:
		return 19321
	}
	return 0
}

func (e *Engine) astrologyTaskValue(r *storage.Role, kind int64, args []any) (int64, error) {
	if key := astrologyTaskKey(kind); key != 0 {
		return Get(r, key), nil
	}
	if kind == 328 {
		return Get(r, 6320), nil
	}
	if kind != 333 || len(args) != 2 {
		return 0, Deny("invalid astrology star condition")
	}
	row := e.Config.Get("Astrology", gameconfig.Number(args[1]))
	if row == nil {
		return 0, Deny("unknown astrology condition")
	}
	var n int64
	seen := map[int64]bool{}
	for _, raw := range row.A("giant") {
		id := gameconfig.Number(raw)
		if !seen[id] && Get(r, Key(1022, id)) > 0 {
			seen[id] = true
			n += Get(r, Key(8022, id))
		}
	}
	return n, nil
}

// Approved local forward-only policy: count actual committed draws after the
// astrology module is unlocked. Never backfill generic historical counters.
// Call only inside the authoritative role transaction after the producer's
// costs/results succeed; the same transaction publishes the unlock and DTs.
func (e *Engine) astrologyTaskEvent(r *storage.Role, kind, count int64) error {
	if Get(r, Key(2004, 5932)) == 0 {
		return nil
	}
	key := astrologyTaskKey(kind)
	if key == 0 || count < 1 {
		return Deny("invalid astrology event")
	}
	n := Get(r, key)
	if n < 0 || n > 9007199254740991-count {
		return Deny("astrology event overflow")
	}
	r.Set(key, n+count)
	return e.astrologyTasks(r)
}

// Only verified producers are eligible. In particular 998 is never true and
// type69 grants remain blocked; a quest unlock is not an inventory award.
func (e *Engine) astrologyTasks(r *storage.Role) error {
	if Get(r, Key(2004, 5932)) == 0 {
		return nil
	}
	s, err := readAstrology(r)
	if err != nil {
		return err
	}
	if !s.Initialized {
		return nil
	}
	changed := false
	for _, id := range []int64{174006, 174008, 174011, 174102, 174103, 174104, 174105} {
		if Get(r, Key(1320, id)) > 0 {
			continue
		}
		row := e.Config.Get("AstrologyTask", id)
		if row == nil || e.Config.Get("Astrology", id) == nil {
			return Deny("missing astrology task")
		}
		conditions := row.A("unlock_con")
		if len(conditions) != 2 {
			return Deny("invalid astrology task condition count")
		}
		ready := true
		for i, raw := range conditions {
			kind, args := Args(raw)
			expected := int64(333)
			if i == 1 {
				expected = map[int64]int64{174006: 344, 174008: 346, 174011: 328, 174102: 356, 174103: 357, 174104: 358, 174105: 359}[id]
			}
			if kind != expected || len(args) == 0 {
				return Deny("unsupported astrology task condition")
			}
			target := gameconfig.Number(args[0])
			if target <= 0 {
				return Deny("invalid astrology task threshold")
			}
			value, er := e.astrologyTaskValue(r, kind, args)
			if er != nil {
				return er
			}
			if value < target {
				ready = false
			}
		}
		if !ready {
			continue
		}
		r.Set(Key(1320, id), true)
		found := false
		for _, v := range s.Pending {
			found = found || v == id
		}
		if !found {
			s.Pending = append(s.Pending, id)
		}
		changed = true
	}
	if !changed {
		return nil
	}
	r.Set(18320, true)
	return writePrivate(r, astrologyStateKey, s)
}
