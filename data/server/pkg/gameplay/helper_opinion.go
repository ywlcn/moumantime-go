package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) helperMonthCard(r *storage.Role, at int64) bool {
	return Get(r, 1025) >= at && Get(r, 1025) > 0
}

// HelperOpinionSync is called at the common role transaction boundary, so
// elapsed collection and daily score snapshots survive reconnects and windows.
func (e *Engine) HelperOpinionSync(r *storage.Role) error {
	if Get(r, Key(2004, 102)) > 0 {
		if err := e.helperDaily(r); err != nil {
			return err
		}
		if err := e.helperSettleUntil(r, e.Sec()); err != nil {
			return err
		}
	}
	if Get(r, Key(2004, 5009)) > 0 {
		return e.opinionDaily(r)
	}
	return nil
}

func (e *Engine) helperDaily(r *storage.Role) error {
	now := e.Sec()
	day := (now + 28800) / 86400
	old, exists := state(r)["helper:day"]
	if !exists {
		old = day
		if last := Get(r, 14076); last > 0 {
			old = (last + 28800) / 86400
		}
		state(r)["helper:day"] = old
	}
	if day > old {
		if err := e.helperSettleUntil(r, (old+1)*86400-28800); err != nil {
			return err
		}
		for _, id := range []int64{2076, 3076, 4076, 12076, 18076} {
			r.Set(id, 0)
		}
		for _, row := range e.Config.Tables["HelperDrop"] {
			id := row.N("tid")
			r.Set(Key(15076, id), 0)
			r.Set(Key(20076, id), 0)
			state(r)[fmt.Sprintf("helper:credit:%d", id)] = 0
		}
		state(r)["helper:day"] = day
		state(r)["helper:last"] = now
	}
	if e.helperMonthCard(r, now) && Get(r, 18076) == 0 {
		r.Set(4076, Get(r, 4076)+e.Config.Constants.N("HELPER_CARD_TIME"))
		r.Set(18076, true)
	}
	r.Set(14076, now)
	return nil
}

func (e *Engine) helperSettleUntil(r *storage.Role, until int64) error {
	last := state(r)["helper:last"]
	if last <= 0 || Get(r, 2076) == 0 {
		state(r)["helper:last"] = until
		return nil
	}
	seconds := min(max(0, until-last), max(0, Get(r, 4076)-Get(r, 3076)))
	if seconds > 86400 {
		return Deny("helper time budget out of range")
	}
	if seconds <= 0 {
		if Get(r, 3076) >= Get(r, 4076) {
			r.Set(2076, 0)
		}
		state(r)["helper:last"] = until
		return nil
	}
	// Local simulation performs HELPER_COLLECT_COUNT manual clicks per second
	// for each unlocked starter resource. No client-supplied counts are trusted.
	clicks := e.Config.Constants.N("HELPER_COLLECT_COUNT")
	gain := e.Config.Get("Leader", Get(r, 5001)).N("collect_rate")
	if clicks <= 0 || gain <= 0 || gain > 9007199254740991/seconds/clicks/2 {
		return Deny("invalid helper resource yield")
	}
	for _, id := range []int64{101, 102} {
		if Get(r, Key(3020, id)) == 0 {
			continue
		}
		item := int64(100001)
		if id == 102 {
			item = 100002
		}
		// The recovered month-card helper skill increases collection efficiency
		// by 1000/1000. Split at the entitlement expiry within this interval.
		paidSeconds := int64(0)
		if end := Get(r, 1025); end > last {
			paidSeconds = min(seconds, end-last)
		}
		amount := gain * clicks * (seconds + paidSeconds)
		if err := e.Grant(r, NewAward(), item, amount); err != nil {
			return err
		}
	}
	for _, row := range e.Config.Tables["HelperDrop"] {
		id := row.N("tid")
		if Get(r, 5001) < row.N("unlock_lv") {
			continue
		}
		key := fmt.Sprintf("helper:credit:%d", id)
		// Original server roll cadence is unavailable. A deterministic credit
		// meter consumes the exact cfg curve as 1/10000 per elapsed second.
		for tick := int64(0); tick < seconds; tick++ {
			limit := row.N("daily_max") * row.N("count")
			if e.helperMonthCard(r, last+tick) {
				limit *= 2
			}
			if Get(r, Key(20076, id)) >= limit {
				break
			}
			rate, err := e.CurveValue(row.N("drop_rate"), Get(r, Key(15076, id))+1)
			if err != nil || rate < 0 || rate > 10000 {
				return Deny("invalid helper drop curve")
			}
			state(r)[key] += rate
			if state(r)[key] < 10000 {
				continue
			}
			state(r)[key] -= 10000
			count := min(row.N("count"), limit-Get(r, Key(20076, id)))
			if count <= 0 || Get(r, Key(16076, id)) > 9007199254740991-count {
				return Deny("helper pending award overflow")
			}
			r.Set(Key(15076, id), Get(r, Key(15076, id))+1)
			r.Set(Key(20076, id), Get(r, Key(20076, id))+count)
			r.Set(Key(16076, id), Get(r, Key(16076, id))+count)
		}
	}
	r.Set(3076, Get(r, 3076)+seconds)
	state(r)["helper:last"] = until
	if Get(r, 3076) >= Get(r, 4076) {
		r.Set(2076, 0)
	}
	return nil
}

func (e *Engine) StartHelper(r *storage.Role, open bool) error {
	if Get(r, Key(2004, 102)) == 0 {
		return Deny("collection helper locked")
	}
	if err := e.HelperOpinionSync(r); err != nil {
		return err
	}
	if !open {
		r.Set(2076, 0)
		return nil
	}
	if Get(r, 13076) == 0 {
		r.Set(13076, true)
		r.Set(4076, Get(r, 4076)+e.Config.Constants.N("HELPER_TRY_TIME"))
	}
	if Get(r, 4076) <= Get(r, 3076) {
		return Deny("collection helper time exhausted")
	}
	r.Set(2076, 1)
	r.Set(19076, true)
	state(r)["helper:last"] = e.Sec()
	return nil
}

func (e *Engine) CollectHelper(r *storage.Role) error {
	if Get(r, Key(2004, 102)) == 0 {
		return Deny("collection helper locked")
	}
	return e.HelperOpinionSync(r)
}

func (e *Engine) HelperWatchAd(r *storage.Role) error {
	if Get(r, Key(2004, 102)) == 0 {
		return Deny("collection helper locked")
	}
	if err := e.HelperOpinionSync(r); err != nil {
		return err
	}
	if Get(r, 12076) >= e.Config.Constants.N("HELPER_AD_DAILY_COUNT") {
		return Deny("helper daily advertisement limit")
	}
	// As in the existing local ad flows, no third-party ad provider is called.
	r.Set(12076, Get(r, 12076)+1)
	r.Set(4076, Get(r, 4076)+e.Config.Constants.N("HELPER_AD_TIME"))
	return nil
}

func (e *Engine) ClaimHelperAward(r *storage.Role) (*Award, error) {
	if err := e.CollectHelper(r); err != nil {
		return nil, err
	}
	a := NewAward()
	for _, row := range e.Config.Tables["HelperDrop"] {
		id := row.N("tid")
		count := Get(r, Key(16076, id))
		if count < 0 {
			return nil, Deny("invalid helper pending reward")
		}
		if err := e.Grant(r, a, id, count); err != nil {
			return nil, err
		}
		r.Set(Key(16076, id), 0)
	}
	return a, nil
}

// CurrentSatisfaction mirrors MOpinion.calcCurSatisfaction in the recovered
// client, including its 50-point empty-state floor and unlocked-only checks.
func (e *Engine) CurrentSatisfaction(r *storage.Role) (int64, error) {
	var config gameconfig.Row
	for _, row := range e.Config.Tables["OpinionLv"] {
		if row.N("player_lv") == Get(r, 5001) {
			config = row
			break
		}
	}
	if config == nil {
		return 50, nil
	}
	current, target := int64(0), int64(0)
	for i, raw := range config.A("req_lv") {
		if i >= len(e.Config.Tables["OpinionBuild"]) {
			break
		}
		id := e.Config.Tables["OpinionBuild"][i].N("tid")
		if Get(r, Key(3020, id)) == 0 {
			continue
		}
		need := gameconfig.Number(raw)
		current += min(need, Get(r, Key(2020, id)))
		target += need
	}
	for _, raw := range config.A("req_soldier_type_lv") {
		id := gameconfig.Number(raw)
		soldier := e.Config.Get("Soldier", id)
		if soldier == nil || Get(r, Key(3020, soldier.N("build"))) == 0 {
			continue
		}
		need := id % 100
		current += min(Get(r, Key(2021, id/100))%100, need)
		target += need
	}
	if target == 0 || current == 0 {
		return 50, nil
	}
	return min(100, current*50/target+50), nil
}

func (e *Engine) opinionDaily(r *storage.Role) error {
	now := e.Sec()
	day := (now + 28800) / 86400
	old, exists := state(r)["opinion:day"]
	if exists && old < day {
		yesterday, previous := int64(0), int64(0)
		if day-old == 1 {
			yesterday, previous = Get(r, 4131), Get(r, Key(2131, 1))
		} else if day-old == 2 {
			previous = Get(r, 4131)
		}
		r.Set(Key(2131, 1), yesterday)
		r.Set(Key(2131, 2), previous)
		r.Set(Key(3131, 1), false)
		r.Set(5131, yesterday >= 50)
		r.Set(4131, 0)
	}
	score, err := e.CurrentSatisfaction(r)
	if err != nil {
		return err
	}
	state(r)["opinion:day"] = day
	r.Set(1131, now)
	r.Set(4131, max(Get(r, 4131), score))
	return nil
}

func (e *Engine) ClaimSatisfaction(r *storage.Role, id int64) (*Award, error) {
	if id != 1 || Get(r, Key(2004, 5009)) == 0 {
		return nil, Deny("satisfaction reward unavailable")
	}
	if err := e.opinionDaily(r); err != nil {
		return nil, err
	}
	a := NewAward()
	if Get(r, Key(3131, 1)) != 0 {
		return a, nil
	}
	if Get(r, 5131) == 0 {
		return nil, Deny("yesterday satisfaction reward unavailable")
	}
	score := Get(r, Key(2131, 1))
	var tier gameconfig.Row
	for _, row := range e.Config.Tables["OpinionRank"] {
		if score >= row.N("req_value") && (tier == nil || row.N("req_value") > tier.N("req_value")) {
			tier = row
		}
	}
	if tier == nil {
		return nil, Deny("satisfaction reward tier missing")
	}
	if err := e.grantLists(r, a, tier.A("award_item"), tier.A("award_count")); err != nil {
		return nil, err
	}
	r.Set(Key(3131, 1), true)
	r.Set(5131, false)
	return a, nil
}
