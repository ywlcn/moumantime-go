package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type SongAutoCity struct {
	City          int64
	Goods, Counts []int64
}

func (e *Engine) SongAutoConfig(r *storage.Role, op string, line int64, cities []int64, data []SongAutoCity) error {
	if Get(r, Key(2004, 5901)) == 0 || e.Config.Get("SongAutoLine", line) == nil || (Get(r, Key(2096, 5)) == 0 && Get(r, Key(1096, 5)) <= e.Sec()) || Get(r, 54164) != 0 {
		return Deny("song automatic route locked or running")
	}
	copyRole := *r
	detachRoleCache(&copyRole)
	copyRole.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		copyRole.Attributes[k] = v
	}
	copyRole.State = map[string]int64{}
	for k, v := range r.State {
		copyRole.State[k] = v
	}
	if err := e.songAutoConfig(&copyRole, op, line, cities, data); err != nil {
		return err
	}
	*r = copyRole
	return nil
}

func songAutoCities(r *storage.Role, line int64) ([]int64, error) {
	raw := r.Attributes[strconv.FormatInt(Key(74164, line), 10)]
	if raw == nil {
		return nil, nil
	}
	s, ok := raw.(string)
	if !ok {
		return nil, Deny("invalid saved song route")
	}
	if s == "" {
		return nil, nil
	}
	out := []int64{}
	for _, part := range strings.Split(s, "|") {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return nil, Deny("invalid saved song city")
		}
		out = append(out, id)
	}
	return out, nil
}

func (e *Engine) songAutoConfig(r *storage.Role, op string, line int64, cities []int64, data []SongAutoCity) error {
	if err := e.SongRefresh(r); err != nil {
		return err
	}
	importing := op == "setAutoBuyCityAndGoods"
	if importing {
		cities = nil
		for _, city := range data {
			cities = append(cities, city.City)
		}
	}
	if op == "setAutoCityLine" || importing {
		if len(cities) > int(e.Config.Constants.N("SONG_AUTO_MAX_CITY_COUNT")) {
			return Deny("song route city limit")
		}
		selected := map[int64]bool{}
		parts := []string{}
		for _, id := range cities {
			if selected[id] || e.Config.Get("SongCity", id) == nil || Get(r, Key(73164, id)) == 0 {
				return Deny("invalid or locked song route city")
			}
			selected[id] = true
			parts = append(parts, fmt.Sprint(id))
		}
		// Disconnected unlocked islands cannot form a native navigable route.
		if len(cities) > 1 {
			reachable := map[int64]bool{cities[0]: true}
			for changed := true; changed; {
				changed = false
				for _, road := range e.Config.Tables["SongCityDistance"] {
					a, b := road.N("city_a"), road.N("city_b")
					if Get(r, Key(73164, a)) == 0 || Get(r, Key(73164, b)) == 0 {
						continue
					}
					if reachable[a] && !reachable[b] {
						reachable[b] = true
						changed = true
					}
					if reachable[b] && !reachable[a] {
						reachable[a] = true
						changed = true
					}
				}
			}
			for _, id := range cities {
				if !reachable[id] {
					return Deny("unreachable song route city")
				}
			}
		}
		r.Set(Key(74164, line), strings.Join(parts, "|"))
		// Replacing a route drops purchases for removed cities; importing replaces
		// all purchases. Both are one transaction with the route string.
		for _, buy := range e.Config.Tables["SongGoodsBuy"] {
			if importing || !selected[buy.N("city")] {
				r.Set(Key(76164, line*10000+buy.N("tid")), 0)
			}
		}
	} else if op != "setAutoBuyGoods" {
		return Deny("unknown song route configuration")
	}
	saved, err := songAutoCities(r, line)
	if err != nil {
		return err
	}
	selected := map[int64]bool{}
	for _, id := range saved {
		selected[id] = true
	}
	car, err := e.SongCarAttributes(r)
	if err != nil {
		return err
	}
	values, err := e.songMarketEffects(r)
	if err != nil {
		return err
	}
	seenCities := map[int64]bool{}
	for _, city := range data {
		if !selected[city.City] || seenCities[city.City] || len(city.Goods) != len(city.Counts) || len(city.Goods) > len(e.Config.Tables["SongGoodsBase"]) {
			return Deny("invalid song automatic purchase city")
		}
		seenCities[city.City] = true
		seen := map[int64]bool{}
		for i, id := range city.Goods {
			buy := e.Config.Get("SongGoodsBuy", id)
			n := city.Counts[i]
			if buy == nil || buy.N("city") != city.City || seen[id] || n < 0 || n > 1000000 {
				return Deny("invalid song automatic goods")
			}
			seen[id] = true
			if n > 0 {
				for _, con := range buy.A("unlock_con") {
					if err = e.Require(r, con, 0); err != nil {
						return err
					}
				}
				limit, err := songFloorProduct(buy.N("buy_limit"), 1000+values[Key(6316, e.Config.Get("SongCity", city.City).N("area"))], 1000)
				if err != nil {
					return err
				}
				if Get(r, Key(2004, 5914)) == 0 && n > limit {
					return Deny("song automatic purchase stock limit")
				}
			}
			r.Set(Key(76164, line*10000+id), n)
		}
		var weight int64
		for _, buy := range e.Config.Tables["SongGoodsBuy"] {
			if buy.N("city") != city.City {
				continue
			}
			n := Get(r, Key(76164, line*10000+buy.N("tid")))
			heavy := e.Config.Get("SongGoodsBase", buy.N("item")).N("heavy")
			value, err := songFloorProduct(n, heavy, 1)
			if err != nil || n < 0 || heavy <= 0 || weight > songSafeMax-value {
				return Deny("song automatic purchase weight overflow")
			}
			weight += value
		}
		if weight > car.Heavy {
			return Deny("song automatic purchase exceeds vehicle capacity")
		}
	}
	return nil
}
