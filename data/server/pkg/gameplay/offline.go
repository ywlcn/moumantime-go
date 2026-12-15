package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
)

// PrepareOffline separates the previous session's production from new online ticks.
// The pending award survives reconnects; claims never recompute it at a new rate.
func (e *Engine) PrepareOffline(r *storage.Role) error {
	// Original migration UI explicitly describes online progress. Reconnect
	// establishes a new clock; it does not spend cards/food during absence.
	state(r)["people:last"] = e.Sec()
	now, last := e.Sec(), Get(r, 5020)
	if last <= 0 {
		r.Set(5020, now)
		return nil
	}
	elapsed := now - last
	if elapsed < e.Config.Constants.N("OFFLINE_MIN_SEC") {
		return nil
	}
	for key := range state(r) {
		if strings.HasPrefix(key, "offline:rate:") {
			delete(state(r), key)
		}
	}
	cardSeconds := e.offlineCardSeconds(r)
	var used int64
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if b.N("type") != 2 || Get(r, Key(3020, id)) == 0 {
			continue
		}
		p, err := e.productionProps(r, id)
		if err != nil {
			return err
		}
		duration := min(elapsed, int64(p[9905])+cardSeconds)
		used = max(used, duration)
		if duration < 0 {
			return Deny("invalid offline duration")
		}
		rate := math.Floor(p[213] * 1000)
		if rate < 0 || rate > 9e12 || float64(duration)*rate > 9e15 {
			return Deny("offline amount exceeds safe limit")
		}
		rem := fmt.Sprintf("production:remainder:%d", id)
		amount, err := e.productionAmount(r, id, last, last+duration, state(r)[rem])
		if err != nil {
			return err
		}
		key := fmt.Sprintf("offline:pending:%d", b.N("res_tid"))
		if state(r)[key] > 9007199254740991-amount/1000 {
			return Deny("offline balance overflow")
		}
		state(r)[key] += amount / 1000
		state(r)[rem] = amount % 1000
		rateKey := fmt.Sprintf("offline:rate:%d", b.N("res_tid"))
		state(r)[rateKey] += int64(rate)
	}
	r.Set(15020, elapsed)
	r.Set(16020, max(0, elapsed-used))
	r.Set(17020, 0)
	r.Set(18020, 0)
	r.Set(5020, now)
	state(r)["offline:cardSeconds"] = cardSeconds
	return nil
}

func (e *Engine) offlineCardSeconds(r *storage.Role) int64 {
	var total int64
	for _, v := range []struct {
		attr     int64
		constant string
	}{{28063, "MOON_CARD_OFFLINE_AWARD_SKILL"}, {29063, "FOREVER_CARD_OFFLINE_AWARD_SKILL"}} {
		if Get(r, v.attr) > 0 {
			values := e.Config.Get("Skill", e.Config.Constants.N(v.constant)).A("value")
			if len(values) > 0 {
				total += max(0, gameconfig.Number(values[0]))
			}
		}
	}
	return total
}

// Extra production uses the rate captured at login, never newly upgraded production.
func (e *Engine) OfflineExtra(r *storage.Role, card bool) (*Award, error) {
	seconds := min(Get(r, 16020), e.Config.Constants.N("OFFLINE_AD_REWARD_TIME"))
	if card {
		seconds = min(Get(r, 16020), e.offlineCardSeconds(r)-state(r)["offline:cardSeconds"])
	} else if Get(r, 17020) > 0 {
		return NewAward(), nil
	}
	if seconds <= 0 {
		return NewAward(), nil
	}
	award := NewAward()
	seen := map[int64]bool{}
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("res_tid")
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		rate := state(r)[fmt.Sprintf("offline:rate:%d", id)]
		amount := float64(rate) * float64(seconds) / 1000
		if amount < 0 || amount > 9e15 {
			return nil, Deny("offline bonus overflow")
		}
		if err := e.Grant(r, award, id, int64(amount)); err != nil {
			return nil, err
		}
	}
	r.Set(16020, Get(r, 16020)-seconds)
	if card {
		state(r)["offline:cardSeconds"] = e.offlineCardSeconds(r)
		r.Set(18020, Get(r, 18020)+seconds)
	} else {
		r.Set(17020, 1)
	}
	return award, nil
}
func (e *Engine) OfflineAward(r *storage.Role) (*Award, error) {
	a := NewAward()
	seen := map[int64]bool{}
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("res_tid")
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		key := fmt.Sprintf("offline:pending:%d", id)
		n := state(r)[key]
		if n <= 0 {
			continue
		}
		if err := e.Grant(r, a, id, n); err != nil {
			return nil, err
		}
		state(r)[key] = 0
	}
	return a, nil
}
