package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SongCityDividend struct {
	City  int64 `json:"city" msgpack:"city"`
	Money int64 `json:"money" msgpack:"money"`
}
type SongArrival struct {
	CityDividendList []SongCityDividend `json:"cityDividendList" msgpack:"cityDividendList"`
	PetExpList       []any              `json:"petExpList" msgpack:"petExpList"`
	AwardData        *Award             `json:"awardData" msgpack:"awardData"`
	RepairValue      int64              `json:"repairValue" msgpack:"repairValue"`
	RepairCost       int64              `json:"repairCost" msgpack:"repairCost"`
}

// The native energy is a speed-up resource, not a departure fee. Only elapsed
// real recovery intervals grant it; first initialization does not mint a cap.
func (e *Engine) SongTravelSync(r *storage.Role) error {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil
	}
	id := e.Config.Constants.N("SONG_DYNASTY_ENERGY_ITEM")
	row := e.Config.Get("Item", id)
	params := row.A("effect_param")
	if id != 154000 || row.N("effect") != 11 || len(params) != 4 {
		return Deny("song energy configuration unavailable")
	}
	interval, cap, step := gameconfig.Number(params[0]), gameconfig.Number(params[1]), gameconfig.Number(params[3])
	if n := Get(r, Key(14005, id)); n > 0 {
		interval = n
	}
	if n := Get(r, Key(5005, id)); n > 0 {
		cap = n
	}
	if err := e.companionEffects(r, func(effect, arg, value int64) error {
		if effect == 8003 && arg == id {
			if value < 0 || step > songSafeMax-value {
				return Deny("song energy recovery overflow")
			}
			step += value
		}
		return nil
	}); err != nil {
		return err
	}
	if interval <= 0 || cap <= 0 || cap > songSafeMax || step <= 0 || step > songSafeMax {
		return Deny("invalid song energy recovery")
	}
	key := "song:energy:anchor"
	now, last := e.Sec(), state(r)[key]
	if last == 0 {
		last = Get(r, Key(4005, id))
		if last <= 0 {
			last = now
		}
		state(r)[key] = last
	}
	current := Get(r, Key(13005, id))
	if current < 0 || current > songSafeMax {
		return Deny("invalid song energy balance")
	}
	if now >= last {
		if current >= cap {
			state(r)[key] = now
		} else if periods := (now - last) / interval; periods > 0 {
			amount, err := songFloorProduct(min(periods, (cap-current+step-1)/step), step, 1)
			if err != nil {
				return err
			}
			if err := e.Grant(r, NewAward(), id, min(cap-current, amount)); err != nil {
				return err
			}
			state(r)[key] = last + periods*interval
		}
	}
	r.Set(Key(4005, id), state(r)[key])
	return nil
}

func (e *Engine) songRoad(a, b int64) gameconfig.Row {
	for _, road := range e.Config.Tables["SongCityDistance"] {
		if road.N("city_a") == a && road.N("city_b") == b || road.N("city_a") == b && road.N("city_b") == a {
			return road
		}
	}
	return nil
}

// Native pathfinding uses only currently unlocked cities. Validate both actual
// edges and minimal distance so the rendered shortest route matches the trip.
func (e *Engine) songPath(r *storage.Role, path []int64) (int64, int64, error) {
	start := Get(r, 2164)
	if len(path) < 1 || len(path) >= len(e.Config.Tables["SongCity"]) || e.Config.Get("SongCity", start) == nil || Get(r, Key(73164, start)) == 0 {
		return 0, 0, Deny("invalid song route")
	}
	seen := map[int64]bool{start: true}
	prev := start
	var distance, damage int64
	for _, city := range path {
		road := e.songRoad(prev, city)
		if seen[city] || e.Config.Get("SongCity", city) == nil || Get(r, Key(73164, city)) == 0 || road == nil || road.N("distance") <= 0 || road.N("cost_durability") < 0 {
			return 0, 0, Deny("song route is locked or disconnected")
		}
		if distance > songSafeMax-road.N("distance") || damage > songSafeMax-road.N("cost_durability") {
			return 0, 0, Deny("song route overflow")
		}
		distance += road.N("distance")
		damage += road.N("cost_durability")
		seen[city] = true
		prev = city
	}
	best := map[int64]int64{start: 0}
	visited := map[int64]bool{}
	for range e.Config.Tables["SongCity"] {
		city, cost := int64(0), songSafeMax
		for id, value := range best {
			if !visited[id] && value < cost {
				city, cost = id, value
			}
		}
		if city == 0 {
			break
		}
		visited[city] = true
		for _, road := range e.Config.Tables["SongCityDistance"] {
			next := int64(0)
			if road.N("city_a") == city {
				next = road.N("city_b")
			} else if road.N("city_b") == city {
				next = road.N("city_a")
			}
			if next == 0 || Get(r, Key(73164, next)) == 0 || road.N("distance") <= 0 || cost > songSafeMax-road.N("distance") {
				continue
			}
			v := cost + road.N("distance")
			old, ok := best[next]
			if !ok || v < old {
				best[next] = v
			}
		}
	}
	if shortest, ok := best[path[len(path)-1]]; !ok || distance != shortest {
		return 0, 0, Deny("song route is not the native shortest path")
	}
	return distance, damage, nil
}

func (e *Engine) SongTravel(r *storage.Role, op string, path []int64, count int64) (any, error) {
	copyRole := songAutoClone(r)
	out, err := e.songTravel(copyRole, op, path, count)
	if err != nil {
		return nil, err
	}
	*r = *copyRole
	return out, nil
}
func (e *Engine) songTravel(r *storage.Role, op string, path []int64, count int64) (any, error) {
	if Get(r, Key(2004, 5901)) == 0 || (Get(r, 54164) != 0 && op != "speedUp") {
		return nil, Deny("song travel locked or auto caravan active")
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	if err := e.SongTravelSync(r); err != nil {
		return nil, err
	}
	now := e.Sec()
	s := state(r)
	switch op {
	case "moveToCity":
		if Get(r, 6164) != 0 || s["song:trip:active"] != 0 {
			return nil, Deny("song caravan already travelling")
		}
		if Get(r, 50164) < 0 {
			return nil, Deny("invalid song debt")
		}
		invested := false
		for _, city := range e.Config.Tables["SongCity"] {
			invested = invested || Get(r, Key(9164, city.N("tid"))) > 0
		}
		if Get(r, 11164) <= 0 && !invested {
			return nil, Deny("song departure requires cargo or city investment")
		}
		distance, damage, err := e.songPath(r, path)
		if err != nil {
			return nil, err
		}
		car, err := e.SongCarAttributes(r)
		if err != nil {
			return nil, err
		}
		s["song:next:repair-value"] = 0
		s["song:next:repair-cost"] = 0
		if err := e.songAutomaticRepair(r, damage); err != nil {
			return nil, err
		}
		if car.Speed <= 0 || car.Speed > songSafeMax || Get(r, 12164) < 0 || damage > car.Durability-Get(r, 12164) {
			return nil, Deny("song vehicle speed or durability insufficient")
		}
		negative, err := songFloorProduct(-distance, 3600, car.Speed)
		if err != nil {
			return nil, err
		}
		seconds := -negative // ceil(x) = -floor(-x), without an overflowing intermediate.
		bonus, err := e.fixedPropertyBonus(r, 71)
		if err != nil {
			return nil, err
		}
		fixedFloat := math.Ceil(float64(e.Config.Constants.N("SONG_MOVE_FIXED_TIME")) * (1 - bonus/1000))
		if math.IsNaN(fixedFloat) || fixedFloat < 0 || fixedFloat > float64(songSafeMax) {
			return nil, Deny("song entry time invalid")
		}
		fixed := int64(fixedFloat)
		if seconds > songSafeMax-fixed || seconds+fixed <= 0 || now > songSafeMax-seconds-fixed {
			return nil, Deny("song travel duration overflow")
		}
		duration := seconds + fixed
		dividends := map[int64]int64{}
		var rate int64
		if err := e.companionEffects(r, func(effect, arg, value int64) error {
			switch effect {
			case 6314:
				if value < 0 || dividends[arg] > songSafeMax-value {
					return Deny("song dividend overflow")
				}
				dividends[arg] += value
			case 6335:
				if value < 0 || rate > songSafeMax-value {
					return Deny("song dividend rate overflow")
				}
				rate += value
			}
			return nil
		}); err != nil {
			return nil, err
		}
		for _, city := range e.Config.Tables["SongCity"] {
			id := city.N("tid")
			v, err := songFloorProduct(dividends[id], 1000+rate, 1000)
			if err != nil {
				return nil, err
			}
			s[fmt.Sprintf("song:trip:dividend:%d", id)] = v
		}
		if err := e.songFollowDeparture(r, distance); err != nil {
			return nil, err
		}
		s["song:trip:rank-period"] = 0
		if e.activityOpen() {
			s["song:trip:rank-period"], _, _ = e.activityPeriod()
		}
		s["song:trip:active"] = 1
		s["song:trip:clock"] = Get(r, 1164)
		s["song:trip:duration"] = duration
		s["song:trip:distance"] = distance
		s["song:trip:destination"] = path[len(path)-1]
		r.Set(3164, now)
		r.Set(4164, duration)
		r.Set(6164, path[len(path)-1])
		r.Set(26164, distance)
		r.Set(48164, fixed)
		r.Set(44164, 0)
		r.Set(13164, Get(r, 12164))
		r.Set(12164, Get(r, 12164)+damage)
		return map[string]any{}, nil
	case "speedUp":
		if s["song:trip:active"] != 1 || Get(r, 6164) == 0 {
			return nil, Deny("song caravan is not travelling")
		}
		unit := e.Config.Constants.N("SONG_DYNASTY_SPEED_TIME")
		left := Get(r, 3164) + Get(r, 4164) - now
		if count <= 0 || unit <= 0 || left <= 0 || count > (left+unit-1)/unit {
			return nil, Deny("song speed-up exceeds remaining journey")
		}
		advance, err := songFloorProduct(count, unit, 1)
		if err != nil {
			return nil, err
		}
		advance = min(advance, left)
		if Get(r, 3164) < advance {
			return nil, Deny("song speed-up time underflow")
		}
		if err := Spend(r, e.Config.Constants.N("SONG_DYNASTY_ENERGY_ITEM"), count); err != nil {
			return nil, err
		}
		if err := songCounter(r, 44164, count); err != nil {
			return nil, err
		}
		if err := songCounter(r, 40164, count); err != nil {
			return nil, err
		}
		if Get(r, 54164) != 0 {
			if err := songCounter(r, 58164, advance); err != nil {
				return nil, err
			}
		}
		r.Set(3164, Get(r, 3164)-advance)
		return map[string]any{}, nil
	case "arriveCity":
		if s["song:trip:active"] != 1 || Get(r, 6164) == 0 || Get(r, 6164) != s["song:trip:destination"] || Get(r, 4164) != s["song:trip:duration"] {
			return nil, Deny("song arrival has no active journey")
		}
		if now < Get(r, 3164)+Get(r, 4164) {
			return nil, Deny("song caravan has not arrived")
		}
		clock, duration := s["song:trip:clock"], s["song:trip:duration"]
		if clock < 0 || duration <= 0 || clock > songSafeMax-duration || Get(r, 1164) != clock {
			return nil, Deny("song journey clock mismatch")
		}
		period := e.Config.Constants.N("SONG_DIVIDEND_DURATION")
		if period <= 0 {
			return nil, Deny("song dividend period unavailable")
		}
		endClock := clock + duration
		periods := endClock/period - clock/period
		out := &SongArrival{CityDividendList: []SongCityDividend{}, PetExpList: []any{}, AwardData: NewAward()}
		out.RepairValue = s["song:next:repair-value"]
		out.RepairCost = s["song:next:repair-cost"]
		if err := e.songFollowArrival(r, out); err != nil {
			return nil, err
		}
		var total, grossTotal int64
		for _, city := range e.Config.Tables["SongCity"] {
			id := city.N("tid")
			money, err := songFloorProduct(s[fmt.Sprintf("song:trip:dividend:%d", id)], periods, 1)
			if err != nil || money < 0 || grossTotal > songSafeMax-money {
				return nil, Deny("song dividend total overflow")
			}
			if money > 0 {
				grossTotal += money
				money, err = songWithholdDebt(r, money)
				if err != nil {
					return nil, err
				}
				out.CityDividendList = append(out.CityDividendList, SongCityDividend{City: id, Money: money})
				total += money
			}
		}
		if grossTotal > 0 {
			if total == 0 {
				out.AwardData.IDs = []int64{Key(13005, 154002)}
				out.AwardData.Counts = []int64{0}
			}
			if err := e.Grant(r, out.AwardData, e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM"), total); err != nil {
				return nil, err
			}
			if err := songCounter(r, 36164, periods); err != nil {
				return nil, err
			}
		}
		if err := songCounter(r, Key(8164, Get(r, 6164)), 1); err != nil {
			return nil, err
		}
		if err := songCounter(r, 35164, s["song:trip:distance"]); err != nil {
			return nil, err
		}
		if err := songCounter(r, 67164, 1); err != nil {
			return nil, err
		}
		r.Set(1164, endClock)
		r.Set(18164, endClock/period)
		r.Set(2164, Get(r, 6164))
		r.Set(3164, 0)
		r.Set(4164, 0)
		r.Set(6164, 0)
		r.Set(26164, 0)
		r.Set(48164, 0)
		r.Set(13164, Get(r, 12164))
		r.Set(33164, 0)
		r.Set(49164, 0)
		for _, goods := range e.Config.Tables["SongGoodsBuy"] {
			r.Set(Key(16164, goods.N("tid")), 0)
		}
		if err := e.songRankTravelAward(r, out.AwardData, s["song:trip:distance"], s["song:trip:rank-period"]); err != nil {
			return nil, err
		}
		s["song:trip:active"] = 0
		if err := e.SongRefresh(r); err != nil {
			return nil, err
		}
		return out, nil
	default:
		return nil, Deny("song travel operation unavailable")
	}
}
