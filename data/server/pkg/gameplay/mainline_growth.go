package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Recovery anchors are durable; reconnect cannot restore a second full allowance.
func (e *Engine) MainlineDerived(r *storage.Role) error {
	// These original client modules synchronously dereference their configured
	// initial row during login, even when no timed activity is currently open.
	if Get(r, Key(2004, 5007)) > 0 && Get(r, 8129) == 0 && len(e.Config.Tables["ResRushType"]) > 0 {
		r.Set(8129, e.Config.Tables["ResRushType"][0].N("tid"))
	}
	if Get(r, Key(2004, 157)) > 0 && Get(r, 7095) == 0 && len(e.Config.Tables["WonderPopularityLv"]) > 0 {
		r.Set(7095, e.Config.Tables["WonderPopularityLv"][0].N("popularity_lv"))
	}
	for _, pair := range [][2]int64{{951, 101038}, {114, 101037}, {998, 101058}, {998, 101046}, {3101, 110203}} {
		if Get(r, Key(2004, pair[0])) == 0 {
			continue
		}
		id := pair[1]
		p := e.Config.Get("Item", id).A("effect_param")
		if len(p) < 4 {
			return Deny("invalid recovery configuration")
		}
		interval, cap, step := gameconfig.Number(p[0]), gameconfig.Number(p[1]), gameconfig.Number(p[3])
		key := fmt.Sprintf("recover:%d", id)
		last, exists := state(r)[key]
		now := e.Sec()
		if !exists {
			state(r)[key] = now
			if Get(r, Key(13005, id)) < cap {
				if err := e.Grant(r, NewAward(), id, cap-Get(r, Key(13005, id))); err != nil {
					return err
				}
			}
		} else if now > last && interval > 0 {
			n := (now - last) / interval
			if Get(r, Key(13005, id)) >= cap {
				state(r)[key] = now
			} else if n > 0 {
				if err := e.Grant(r, NewAward(), id, min(cap-Get(r, Key(13005, id)), n*step)); err != nil {
					return err
				}
				state(r)[key] = last + n*interval
			}
		}
		r.Set(Key(4005, id), state(r)[key])
	}
	if Get(r, Key(2004, 164)) > 0 && Get(r, 4098) == 0 {
		r.Set(4098, 1)
	}
	if row := e.carLevel(r); row != nil {
		r.Set(97099, row.N("car_arm"))
	}
	if Get(r, Key(2004, 990)) > 0 && Get(r, 8074) == 0 {
		r.Set(8074, 1)
	}
	if Get(r, 5034) == 0 {
		r.Set(5034, 1)
	}
	return nil
}

func (e *Engine) Tour(r *storage.Role, mapType int64, batch bool) (any, error) {
	if Get(r, Key(2004, 951)) == 0 {
		return nil, Deny("tour locked")
	}
	pool := []gameconfig.Row{}
	for _, row := range e.Config.Tables["Tour"] {
		if e.Config.Get("Build", row.N("tid")).N("map") == mapType && Get(r, Key(3020, row.N("tid"))) > 0 {
			pool = append(pool, row)
		}
	}
	if len(pool) == 0 {
		return nil, Deny("no unlocked tour destination")
	}
	n := int64(1)
	if batch {
		n = min(e.Config.Constants.N("TOUR_BATCH_COUNT"), Get(r, Key(13005, 101038)))
	}
	if n < 1 {
		return nil, Deny("no tour energy")
	}
	if err := Spend(r, 101038, n); err != nil {
		return nil, err
	}
	a := NewAward()
	destinations := []int64{}
	for i := int64(0); i < n; i++ {
		// Local itinerary cycles through unlocked destinations; reward amounts are configured.
		row := pool[(Get(r, 4066)+i)%int64(len(pool))]
		items, counts := row.A("base_reward_item"), row.A("base_reward_count")
		if len(items) != len(counts) {
			return nil, Deny("invalid tour rewards")
		}
		for j, raw := range items {
			item, n := gameconfig.Number(raw), gameconfig.Number(counts[j])
			if item == 110005 {
				var err error
				n, err = e.fixedValue(r, 8, n)
				if err != nil {
					return nil, err
				}
			}
			if err := e.Grant(r, a, item, n); err != nil {
				return nil, err
			}
		}
		if err := e.tourBonus(r, a, row, Get(r, 4066)+i+1); err != nil {
			return nil, err
		}
		destinations = append(destinations, row.N("tid"))
	}
	day := (e.Sec() + 28800) / 86400
	if state(r)["tour:day"] != day {
		state(r)["tour:day"] = day
		r.Set(5066, 0)
	}
	r.Set(4066, Get(r, 4066)+n)
	r.Set(5066, Get(r, 5066)+n)
	if err := e.astrologyTaskEvent(r, 346, n); err != nil {
		return nil, err
	}
	return map[string]any{"award": a, "buildTidL": destinations}, nil
}

func (e *Engine) carLevel(r *storage.Role) gameconfig.Row {
	return e.Config.CarLevel(Get(r, 3098), Get(r, 4098))
}
func (e *Engine) Car(r *storage.Role, op string, id int64) error {
	if Get(r, Key(2004, 164)) == 0 {
		return Deny("car locked")
	}
	row := e.Config.Get("Car", id)
	switch op {
	case "carStarLevelUp", "carBaseAddExp", "carBaseStarUp":
		current := e.carLevel(r)
		if current == nil {
			return Deny("car level unavailable")
		}
		next := e.Config.Get("CarStarLevel", current.N("tid")+1)
		if next == nil {
			return Deny("car level maximum")
		}
		// Legacy request wrappers have no current UI callers. Local compatibility
		// uses the same cfg556 cost and next state as the active unified upgrade.
		if op == "carBaseAddExp" && next.N("star") != current.N("star") {
			return Deny("car must advance star first")
		}
		if op == "carBaseStarUp" && next.N("star") == current.N("star") {
			return Deny("car level must reach star boundary")
		}
		if err := spendScaled(r, current.A("cost_item"), current.A("cost_item_num"), 1, 1000); err != nil {
			return err
		}
		r.Set(3098, next.N("star"))
		r.Set(4098, next.N("level"))
		r.Set(10098, next.N("tid"))
		r.Set(7098, Get(r, 7098)+1)
	case "unlockCar":
		if row == nil || row.N("unlock_car_star") > Get(r, 3098) || row.N("need_age") > Get(r, 1007) {
			return Deny("car requirements incomplete")
		}
		if Get(r, Key(1098, id)) > 0 {
			return nil
		}
		if row.N("cost_count") > 0 {
			if err := Spend(r, row.N("cost_item"), row.N("cost_count")); err != nil {
				return err
			}
		}
		r.Set(Key(1098, id), 1)
		r.Set(Key(5098, id), 1)
		if Get(r, 2098) == 0 {
			r.Set(2098, id)
		}
	case "setUseCar":
		if id != 0 && (row == nil || Get(r, Key(1098, id)) == 0) {
			return Deny("car not owned")
		}
		r.Set(2098, id)
	case "carImprove":
		if row == nil || Get(r, Key(1098, id)) == 0 || row.N("improvement_item") == 0 || row.N("improvement_count") <= 0 {
			return Deny("car cannot improve")
		}
		if Get(r, Key(8098, id)) >= 1000000 {
			return Deny("car improvement limit")
		}
		if err := Spend(r, row.N("improvement_item"), row.N("improvement_count")); err != nil {
			return err
		}
		r.Set(Key(8098, id), Get(r, Key(8098, id))+1)
	default:
		return Deny("unknown car operation")
	}
	return nil
}

// grantCarVoucher accepts a type-32 car item from mail or other rewards.
// A voucher whose cost_item or show_name matches a car unlocks that car.
// The first copy pays the unlock cost; further copies stay in the bag as improvement material.
func (e *Engine) grantCarVoucher(r *storage.Role, a *Award, id, n int64) error {
	item := e.Config.Get("Item", id)
	if item == nil || item.N("type") != 32 || item.N("effect") != 0 || n < 1 {
		return Deny("invalid car voucher")
	}
	current := Get(r, Key(13005, id))
	if n > 9007199254740991 || current > 9007199254740991-n || Get(r, Key(2005, id)) > 9007199254740991-n {
		return Deny("inventory overflow")
	}
	r.Set(Key(13005, id), current+n)
	r.Set(Key(2005, id), Get(r, Key(2005, id))+n)
	a.IDs = append(a.IDs, Key(13005, id))
	a.Counts = append(a.Counts, n)
	car := e.carForVoucher(item)
	if car == nil || Get(r, Key(1098, car.N("tid"))) > 0 {
		return nil
	}
	cost := car.N("cost_count")
	if cost < 0 || cost > n {
		return nil
	}
	if cost > 0 {
		if err := Spend(r, id, cost); err != nil {
			return err
		}
		a.Counts[len(a.Counts)-1] -= cost
		if a.Counts[len(a.Counts)-1] == 0 {
			a.IDs = a.IDs[:len(a.IDs)-1]
			a.Counts = a.Counts[:len(a.Counts)-1]
		}
	}
	tid := car.N("tid")
	r.Set(Key(1098, tid), 1)
	r.Set(Key(5098, tid), 1)
	a.IDs = append(a.IDs, Key(1098, tid), Key(5098, tid))
	a.Counts = append(a.Counts, 1, 1)
	if Get(r, 2098) == 0 {
		r.Set(2098, tid)
		a.IDs = append(a.IDs, 2098)
		a.Counts = append(a.Counts, tid)
	}
	if Get(r, Key(2004, 164)) == 0 {
		r.Set(Key(2004, 164), 1)
		now := e.Sec()
		if now < 1 {
			now = 1
		}
		r.Set(Key(4004, 164), now)
		a.IDs = append(a.IDs, Key(2004, 164), Key(4004, 164))
		a.Counts = append(a.Counts, 1, now)
	}
	return nil
}

func (e *Engine) carForVoucher(item gameconfig.Row) gameconfig.Row {
	id := item.N("tid")
	for _, car := range e.Config.Tables["Car"] {
		if id != 0 && car.N("cost_item") == id {
			return car
		}
	}
	name := fmt.Sprint(item["show_name"])
	if name == "" || name == "0" || name == "<nil>" {
		return nil
	}
	for _, car := range e.Config.Tables["Car"] {
		if fmt.Sprint(car["show_name"]) == name && car.N("cost_item") == 0 {
			return car
		}
	}
	return nil
}

func (e *Engine) tourBonus(r *storage.Role, a *Award, row gameconfig.Row, lifetime int64) error {
	items, counts, rates := row.A("reward_item"), row.A("reward_count"), row.A("item_rate")
	if len(items) != len(counts) || len(items) != len(rates) {
		return Deny("invalid tour rewards")
	}
	var total int64
	for _, w := range rates {
		n := gameconfig.Number(w)
		if n < 0 {
			return Deny("invalid tour rewards")
		}
		total += n
	}
	if total > 0 {
		roll, err := randomBelow(total)
		if err != nil {
			return err
		}
		for i, w := range rates {
			roll -= gameconfig.Number(w)
			if roll < 0 {
				if err := e.Grant(r, a, gameconfig.Number(items[i]), gameconfig.Number(counts[i])); err != nil {
					return err
				}
				break
			}
		}
	}
	mates, mateRates := row.A("mate"), row.A("mate_rate")
	if len(mates) == 0 || len(mates) != len(mateRates) {
		return nil
	}
	meet := lifetime >= 5 && e.mateCount(r) == 0
	if !meet {
		roll, err := randomBelow(1000)
		if err != nil {
			return err
		}
		meet = roll < row.N("rate")
	}
	if !meet {
		return nil
	}
	var sum int64
	for _, w := range mateRates {
		n := gameconfig.Number(w)
		if n < 0 {
			return Deny("invalid tour mate")
		}
		sum += n
	}
	if sum <= 0 {
		return nil
	}
	roll, err := randomBelow(sum)
	if err != nil {
		return err
	}
	var mate int64
	for i, w := range mateRates {
		roll -= gameconfig.Number(w)
		if roll < 0 {
			mate = gameconfig.Number(mates[i])
			break
		}
	}
	if mate == 0 || e.Config.Get("Mate", mate) == nil {
		return nil
	}
	if Get(r, Key(1023, mate)) > 0 {
		charm := e.Config.Constants.N("TOUR_MATE_ADD_CHARM")
		cur := Get(r, Key(2023, mate))
		if charm > 0 && cur <= 9007199254740991-charm {
			r.Set(Key(2023, mate), cur+charm)
		}
		return e.MateDerived(r)
	}
	return e.unlockMate(r, mate)
}
