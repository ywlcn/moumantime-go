package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) schoolSource(r *storage.Role) (*SchoolProduction, SchoolEconomy, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil, SchoolEconomy{}, Deny("school unavailable")
	}
	if err := e.SchoolGrowthSync(r); err != nil {
		return nil, SchoolEconomy{}, err
	}
	if err := e.SchoolProductionSync(r); err != nil {
		return nil, SchoolEconomy{}, err
	}
	p, err := e.schoolProduction(r)
	if err != nil {
		return nil, SchoolEconomy{}, err
	}
	props, err := e.SchoolEconomy(r)
	return p, props, err
}

// The native road only displays six people, with at least two seconds between
// arrivals. This persisted local bucket also bounds duplicate concurrent clicks.
func (e *Engine) SchoolNormalSummon(r *storage.Role) error {
	p, props, err := e.schoolSource(r)
	if err != nil {
		return err
	}
	now := e.Sec() * 1000
	if now < p.RoadMS {
		return Deny("school road clock moved backwards")
	}
	refill := (now - p.RoadMS) / 2000
	if refill > 0 {
		p.RoadTokens = min(e.Config.Constants.N("SCHOOL_ROAD_PEOPLE_MAX"), p.RoadTokens+refill)
		p.RoadMS += refill * 2000
	}
	if p.RoadTokens <= 0 {
		return Deny("no school road student available")
	}
	if err = e.schoolEnqueue(r, p, props, 1, now); err != nil {
		return err
	}
	p.RoadTokens--
	if Get(r, 23112) >= 9007199254740991 {
		return Deny("school manual enrollment overflow")
	}
	r.Set(23112, Get(r, 23112)+1)
	return e.schoolProjectProduction(r, p, props)
}

func (e *Engine) SchoolAutoSummon(r *storage.Role) error {
	p, props, err := e.schoolSource(r)
	if err != nil {
		return err
	}
	if Get(r, Key(1112, 701)) == 0 {
		return Deny("school street unavailable")
	}
	now := e.Sec() * 1000
	last := Get(r, 16112)
	if last == 0 {
		last = p.LastMS
		r.Set(16112, last)
	}
	if now-last < props.SummonCD {
		return Deny("school auto enrollment not ready")
	}
	if err = e.schoolEnqueue(r, p, props, props.SummonCount, now); err != nil {
		return err
	}
	if Get(r, 24112) > 9007199254740991-props.SummonCount {
		return Deny("school auto enrollment overflow")
	}
	r.Set(24112, Get(r, 24112)+props.SummonCount)
	r.Set(16112, now)
	return e.schoolProjectProduction(r, p, props)
}

func schoolShiftClock(p *SchoolProduction, delta int64) {
	for _, st := range p.Streams {
		for i, start := range st.Starts {
			if start > 0 {
				st.Starts[i] += delta
			}
		}
	}
	p.LastMS += delta
}

func (e *Engine) SchoolSettle(r *storage.Role) (SchoolHarvest, error) {
	p, props, err := e.schoolSource(r)
	if err != nil {
		return SchoolHarvest{}, err
	}
	if err = e.SettleProduction(r); err != nil {
		return SchoolHarvest{}, err
	}
	out, err := e.schoolClaim(r, p)
	if err != nil {
		return out, err
	}
	// Resume frozen queues at the real clock after the configured offline cap.
	schoolShiftClock(p, e.Sec()*1000-p.LastMS)
	return out, e.schoolProjectProduction(r, p, props)
}

func (e *Engine) SchoolItemSettle(r *storage.Role, count int64) (SchoolHarvest, error) {
	if count < 1 || count > maxConsumableCount {
		return SchoolHarvest{}, Deny("invalid school speed card count")
	}
	p, props, err := e.schoolSource(r)
	if err != nil {
		return SchoolHarvest{}, err
	}
	if err = Spend(r, 110200, count); err != nil {
		return SchoolHarvest{}, err
	}
	now := e.Sec() * 1000
	schoolShiftClock(p, now-p.LastMS)
	duration := count * e.Config.Constants.N("SCHOOL_SUMMON_ITEM_TIME") * 1000
	end := now + duration
	last := Get(r, 16112)
	if last <= 0 {
		last = now
	}
	// An acceleration card explicitly advances both enrollment and study time.
	// Every virtual enrollment still uses the real street batch and cooldown.
	if Get(r, Key(1112, 701)) != 0 {
		last, err = e.schoolAccelerateSummon(r, p, props, now, end, last)
		if err != nil {
			return SchoolHarvest{}, err
		}
	}
	if err = e.schoolAdvanceAt(r, p, props, end); err != nil {
		return SchoolHarvest{}, err
	}
	schoolShiftClock(p, -duration)
	if Get(r, Key(1112, 701)) != 0 {
		r.Set(16112, last-duration)
	}
	if Get(r, 22112) > 9007199254740991-count {
		return SchoolHarvest{}, Deny("school speed card counter overflow")
	}
	r.Set(22112, Get(r, 22112)+count)
	if err = e.SettleProduction(r); err != nil {
		return SchoolHarvest{}, err
	}
	out, err := e.schoolClaim(r, p)
	if err != nil {
		return out, err
	}
	return out, e.schoolProjectProduction(r, p, props)
}

func (e *Engine) SchoolAdAward(r *storage.Role, all bool) (*Award, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil, Deny("school unavailable")
	}
	day := (e.Sec() + 28800) / 86400
	if (Get(r, 30112)+28800)/86400 != day {
		r.Set(31112, 0)
	}
	remaining := e.Config.Constants.N("SCHOOL_AD_COUNT") - Get(r, 31112)
	if remaining <= 0 {
		return nil, Deny("school daily ad reward limit reached")
	}
	n := int64(1)
	if all {
		n = remaining
	}
	a := NewAward()
	ids, counts := e.Config.Constants.A("SCHOOL_AD_AWARD"), e.Config.Constants.A("SCHOOL_AD_AWARD_COUNT")
	for i, id := range ids {
		if i >= len(counts) {
			return nil, Deny("school ad award shape mismatch")
		}
		if err := e.Grant(r, a, gameconfig.Number(id), gameconfig.Number(counts[i])*n); err != nil {
			return nil, err
		}
	}
	r.Set(30112, e.Sec())
	r.Set(31112, Get(r, 31112)+n)
	return a, nil
}
