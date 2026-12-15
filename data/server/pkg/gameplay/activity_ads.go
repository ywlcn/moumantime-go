package gameplay

import "shiguang/pkg/storage"

func (e *Engine) AdDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["ad:daily-day"]; ok && old >= day {
		return
	}
	state(r)["ad:daily-day"] = day
	r.Set(1136, 0)
	r.Set(2136, day*86400-28800)
}

// Ads are free in local compatibility mode. Completion is optional telemetry,
// never an eligibility requirement or a paid subscription entitlement.
func (e *Engine) AdViewed(r *storage.Role) error {
	seq := state(r)["ad:sequence"]
	if seq == 0 {
		return nil
	}
	if state(r)["ad:completed-sequence"] == seq {
		return nil
	}
	state(r)["ad:completed-sequence"] = seq
	state(r)["ad:completed-placement"] = state(r)["ad:started-placement"]
	state(r)["ad:completed-at"] = e.Sec()
	state(r)["ad:completed-count"]++
	return nil
}

func (e *Engine) EveryDayAdReward(r *storage.Role) (*Award, error) {
	e.AdDaily(r)
	available := false
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") == 12 && Get(r, Key(3020, b.N("tid"))) > 0 {
			available = true
			break
		}
	}
	if !available {
		return nil, Deny("daily ad reward locked")
	}
	if Get(r, 1136) >= e.Config.Constants.N("EVERYDAY_AD_COUNT") || (Get(r, 3136) > 0 && e.Sec()-Get(r, 3136) < e.Config.Constants.N("EVERYDAY_AD_CD")) {
		return nil, Deny("daily ad limit or cooldown")
	}
	a := NewAward()
	if err := e.grantLists(r, a, e.Config.Constants.A("EVERYDAY_AD_REWARD"), e.Config.Constants.A("EVERYDAY_AD_REWARD_COUNT")); err != nil {
		return nil, err
	}
	r.Set(1136, Get(r, 1136)+1)
	r.Set(3136, e.Sec())
	return a, nil
}
