package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Cost is constant until the next configured summon-count boundary.
func (e *Engine) summonCostSegment(r *storage.Role) (cost, count int64, err error) {
	row := e.Config.Get("ComLv", e.Config.Constants.N("SUMMON_COST"))
	if row == nil || row.N("type") != 1 || len(row.A("arg1s")) != len(row.A("arg2s")) {
		return 0, 0, Deny("invalid recruitment curve")
	}
	lv := Get(r, 22002) + 1
	cost = -1
	count = math.MaxInt64
	for i, raw := range row.A("arg1s") {
		boundary := gameconfig.Number(raw)
		if boundary <= lv {
			cost = gameconfig.Number(row.A("arg2s")[i])
		} else {
			count = min(count, boundary-lv)
		}
	}
	if cost < 0 {
		return 0, 0, Deny("missing recruitment cost")
	}
	return cost, count, nil
}

func (e *Engine) PeopleRate(r *storage.Role) (int64, error) {
	p, err := e.productionProps(r, 0)
	if err != nil {
		return 0, err
	}
	rate := math.Ceil((float64(e.Config.Constants.N("CARD_INIT_RATE")) + p[9910]) * (1000 + p[9928]) / 1000)
	if rate < 0 || rate > 1000000000 || math.IsNaN(rate) {
		return 0, Deny("invalid migration rate")
	}
	r.Set(44099, int64(p[9910]))
	r.Set(45099, int64(p[9928]))
	r.Set(2002, int64(rate))
	return int64(rate), nil
}

// SettlePeople advances durable whole-second population progress. Work is
// bounded by rate/cost/resource boundaries, not by the offline duration.
func (e *Engine) SettlePeople(r *storage.Role) error {
	now := e.Sec()
	last := state(r)["people:last"]
	if last <= 0 {
		state(r)["people:last"] = now
		return nil
	}
	if now <= last {
		return nil
	}
	if Get(r, 4002) == 0 && Get(r, 7002) == 0 && Get(r, 6002) == 0 {
		state(r)["people:last"] = now
		return nil
	}
	rate, err := e.PeopleRate(r)
	if err != nil {
		return err
	}
	start := Get(r, 15002)
	end := start + Get(r, 14002)
	for from := last; from < now; {
		to := now
		mult := int64(1)
		if from < start {
			to = min(to, start)
		} else if from < end {
			to = min(to, end)
			mult = max(1, e.Config.Constants.N("PEOPLE_ADD_RATE")/1000)
		}
		if err = e.settlePeopleSpan(r, to-from, rate, mult); err != nil {
			return err
		}
		from = to
	}
	state(r)["people:last"] = now
	return nil
}

func (e *Engine) settlePeopleSpan(r *storage.Role, seconds, rate, mult int64) error {
	const safe = int64(9007199254740991)
	cardValue := e.Config.Constants.N("CARD_SUMMON_COUNT")
	if cardValue <= 0 {
		return Deny("invalid migration card size")
	}
	for seconds > 0 {
		space := max(0, Get(r, 5002)-Get(r, Key(13005, 100000)))
		if space == 0 {
			return nil
		}
		queue := Get(r, 7002)
		cards := int64(0)
		if Get(r, 6002) != 0 && Get(r, Key(2004, 162)) != 0 {
			cards = Get(r, Key(13005, 110124))
		}
		if queue < 0 || cards < 0 || cards > (safe-queue)/cardValue {
			return Deny("migration queue overflow")
		}
		pool := queue + cards*cardValue
		cardRate := int64(0)
		if Get(r, Key(2004, 162)) != 0 {
			cardRate = min(rate*mult, pool)
		}
		autoGain, cost, boundary := int64(0), int64(0), int64(math.MaxInt64)
		food := Get(r, Key(13005, 100002))
		if Get(r, 4002) != 0 && Get(r, Key(2004, 142)) != 0 {
			var er error
			cost, boundary, er = e.summonCostSegment(r)
			if er != nil {
				return er
			}
			if cost <= food {
				autoGain = mult
			}
		}
		if cardRate+autoGain == 0 {
			return nil
		}
		if autoGain == 0 {
			boundary = math.MaxInt64
		}
		steps := min(seconds, space/(cardRate+autoGain), boundary)
		if cardRate > 0 {
			steps = min(steps, pool/cardRate)
		}
		if autoGain > 0 && cost > 0 {
			steps = min(steps, food/cost)
		}
		if steps == 0 {
			steps = 1
		}
		// At the final partial tick cards take priority, as in the client preview.
		cardGain := min(space, pool, steps*cardRate)
		autoCount := steps
		if autoGain == 0 {
			autoCount = 0
		} else {
			autoCount = min(autoCount, (space-cardGain+autoGain-1)/autoGain)
		}
		if cost > 0 {
			autoCount = min(autoCount, food/cost)
		}
		actualAuto := min(space-cardGain, autoCount*autoGain)
		if cardGain > 0 {
			usedCards := max(0, (cardGain-queue+cardValue-1)/cardValue)
			if usedCards > 0 {
				if err := Spend(r, 110124, usedCards); err != nil {
					return err
				}
			}
			r.Set(7002, queue+usedCards*cardValue-cardGain)
			r.Set(10002, Get(r, 10002)+cardGain)
		}
		if autoCount > 0 {
			if err := Spend(r, 100002, autoCount*cost); err != nil {
				return err
			}
			r.Set(22002, Get(r, 22002)+autoCount)
		}
		if err := e.Grant(r, NewAward(), 100000, cardGain+actualAuto); err != nil {
			return err
		}
		seconds -= steps
	}
	return nil
}

func (e *Engine) SetAutoPeople(r *storage.Role, card, enabled bool) error {
	mod, key := int64(142), int64(4002)
	if card {
		mod, key = 162, 6002
	}
	if Get(r, Key(2004, mod)) == 0 {
		return Deny("automatic recruitment locked")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(key, enabled)
	return nil
}

func (e *Engine) UseSummonCard(r *storage.Role, count int64) error {
	if Get(r, Key(2004, 162)) == 0 || count < 1 || count > 99999 {
		return Deny("invalid migration card use")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	value := e.Config.Constants.N("CARD_SUMMON_COUNT")
	if value <= 0 || Get(r, 7002) > 9007199254740991-count*value {
		return Deny("migration queue overflow")
	}
	if err := Spend(r, 110124, count); err != nil {
		return err
	}
	r.Set(7002, Get(r, 7002)+count*value)
	return nil
}
