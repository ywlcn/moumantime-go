package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local simulation: seven-day rounds based on persisted server opening time.
// First round is ordinary; subsequent rounds enable the native mess-time mode.
// Reserves start at zero and accrue from elapsed time, never from a UI fixture.
func (e *Engine) WarFoundationSync(r *storage.Role) error {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil
	}
	if err := e.WarRecoverItem(r); err != nil {
		return err
	}
	if Get(r, 22043) == 0 {
		r.Set(22043, 1)
	}
	opened := Get(r, 3061)
	clock, err := readPrivate[WarWorldClock](r, "war:world-clock")
	if err != nil {
		return err
	}
	if clock.Opened > 0 {
		opened = clock.Opened
	}
	if opened <= 0 || opened > e.Sec() {
		opened = e.Sec()
	}
	round := int64(1) + (e.Sec()-opened)/(7*86400)
	r.Set(52041, round)
	r.Set(62041, round > 1)
	r.Set(36041, opened+(round-1)*7*86400)
	r.Set(39041, opened+round*7*86400)
	start, end := opened+(round-1)*7*86400, opened+round*7*86400
	oldGroup := Get(r, 63041)
	if oldGroup != 0 && oldGroup != round {
		r.Set(Key(49041, oldGroup), 0)
	}
	r.Set(63041, round)
	if err = e.warOfficialExpire(r); err != nil {
		return err
	}
	r.Set(Key(49041, round), 1)
	r.Set(Key(86041, 12), (start+6*86400)*1000)
	r.Set(Key(86041, 13), end*1000)
	r.Set(12042, round)
	r.Set(13042, 1)
	r.Set(14042, 1)
	stage := int64(12)
	if e.Sec() >= start+6*86400 {
		stage = 15
	}
	r.Set(16042, stage)
	targetMap := int64(1)
	if round > 1 {
		targetMap = 2
	}
	currentCity := e.Config.Get("WarCity", Get(r, 21041))
	if currentCity == nil || currentCity.N("map") != targetMap {
		var city gameconfig.Row
		for _, row := range e.Config.Tables["WarCity"] {
			if row.N("map") == targetMap && (city == nil || row.N("tid") < city.N("tid")) {
				city = row
			}
		}
		if city == nil {
			return Deny("war starting map missing")
		}
		r.Set(21041, city.N("tid"))
		r.Set(25041, city.N("tid"))
		r.Set(58041, city.N("tid"))
		r.Set(71041, city.N("map"))
		if currentCity != nil {
			if err := e.warMapTransition(r); err != nil {
				return err
			}
		}
	}
	openingBase, err := e.warOpeningBase(r)
	if err != nil {
		return err
	}
	r.Set(Key(50041, round), openingBase*1000)
	rate, cap := e.Config.Constants.N("WAR_SUPPORT_RATE"), e.Config.Constants.N("WAR_SUPPORT_STOCK_LIMIT")
	if round > 1 {
		rate, cap = e.Config.Constants.N("WAR_MESS_SUPPORT_RATE"), e.Config.Constants.N("WAR_MESS_SUPPORT_STOCK_LIMIT")
	}
	last := Get(r, 77041)
	if last > 0 && last <= e.Sec() {
		// Settle old rates before installing the next round's rate.
		rem, err := readPrivate[int64](r, "war:reserve-remainder")
		if err != nil {
			return err
		}
		oldRate, oldCap := Get(r, 34041), Get(r, 78041)
		if oldRate > 0 && oldCap > 0 {
			elapsed := min(e.Sec()-last, oldCap*3600/oldRate+3600)
			units := elapsed*oldRate + rem
			n := units / 3600
			rem = units % 3600
			count := min(oldCap, Get(r, 76041)+n)
			r.Set(76041, count)
			if count == oldCap {
				rem = 0
			}
			if err = writePrivate(r, "war:reserve-remainder", rem); err != nil {
				return err
			}
		}
	}
	r.Set(77041, e.Sec())
	r.Set(34041, rate)
	r.Set(78041, cap)
	return e.WarTrainingSync(r)
}

func (e *Engine) WarSummon(r *storage.Role, list []any) error {
	if Get(r, Key(2004, 5006)) == 0 || len(list) == 0 || len(list) > 4 {
		return Deny("war reserves unavailable")
	}
	if err := e.WarFoundationSync(r); err != nil {
		return err
	}
	seen := map[int64]bool{}
	total := int64(0)
	for _, raw := range list {
		v, ok := raw.(map[string]any)
		if !ok {
			return Deny("invalid summon entry")
		}
		x := gameconfig.Row(v)
		k, n := x.N("soldierType"), x.N("count")
		if seen[k] || len(x) != 2 || n <= 0 || n > 9007199254740991 || e.Config.Get("SoldierType", k) == nil || e.Config.Get("Soldier", Get(r, Key(2021, k))) == nil || Get(r, Key(89041, k)) != 0 || n > Get(r, Key(37041, k))-Get(r, Key(90041, k)) {
			return Deny("invalid summon quantity or busy team")
		}
		seen[k] = true
		total += n
	}
	if total > Get(r, 76041)+Get(r, 79041) {
		return Deny("insufficient actual reserves")
	}
	fromNatural := min(total, Get(r, 76041))
	r.Set(76041, Get(r, 76041)-fromNatural)
	r.Set(79041, Get(r, 79041)-(total-fromNatural))
	for _, raw := range list {
		x := gameconfig.Row(raw.(map[string]any))
		k := x.N("soldierType")
		r.Set(Key(90041, k), Get(r, Key(90041, k))+x.N("count"))
	}
	return nil
}

// A round map transfer retires old-world movement; actual surviving troops remain.
func (e *Engine) warMapTransition(r *storage.Role) error {
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return err
	}
	for kind, m := range moves {
		m.State = 0
		m.Start = Get(r, 21041)
		m.Target = m.Start
		m.Path = []int64{}
		m.Begin = 0
		m.End = 0
		m.Round = Get(r, 63041)
		r.Set(Key(89041, kind), 0)
	}
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return err
	}
	attacks, err := readWarAssaults(r)
	if err != nil {
		return err
	}
	for kind, a := range attacks {
		if !a.Finished {
			a.Finished = true
			r.Set(Key(89041, kind), 0)
		}
	}
	return writePrivate(r, "war:assault", attacks)
}
