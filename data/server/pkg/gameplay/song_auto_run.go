package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"time"
)

type SongAutoResult struct {
	ArriveCount  int64           `json:"arriveCount" msgpack:"arriveCount"`
	StopReason   int64           `json:"stopReason" msgpack:"stopReason"`
	SpeedSec     int64           `json:"speedSec" msgpack:"speedSec"`
	Dividend     int64           `json:"dividend" msgpack:"dividend"`
	Profit       int64           `json:"profit" msgpack:"profit"`
	ExtAwardList []SongAutoAward `json:"extAwardList" msgpack:"extAwardList"`
}
type SongAutoAward struct {
	Tid   int64 `json:"tid" msgpack:"tid"`
	Count int64 `json:"count" msgpack:"count"`
}

func songAutoClone(r *storage.Role) *storage.Role {
	c := *r
	detachRoleCache(&c)
	c.Data = map[string]json.RawMessage{}
	for k, v := range r.Data {
		c.Data[k] = append(json.RawMessage(nil), v...)
	}
	c.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		c.Attributes[k] = v
	}
	c.State = map[string]int64{}
	for k, v := range r.State {
		c.State[k] = v
	}
	return &c
}

// The server reconstructs paths from unlocked roads. Client paths are only
// consistency checks and cannot change distance, duration or destinations.
func (e *Engine) songAutoPath(r *storage.Role, from, to int64) ([]int64, error) {
	if from == to {
		return []int64{}, nil
	}
	distance, previous, seen := map[int64]int64{from: 0}, map[int64]int64{}, map[int64]bool{}
	for range e.Config.Tables["SongCity"] {
		id, cost := int64(0), songSafeMax
		for _, row := range e.Config.Tables["SongCity"] {
			v := row.N("tid")
			d, ok := distance[v]
			if ok && !seen[v] && d < cost {
				id, cost = v, d
			}
		}
		if id == 0 {
			break
		}
		if id == to {
			break
		}
		seen[id] = true
		for _, road := range e.Config.Tables["SongCityDistance"] {
			a, b := road.N("city_a"), road.N("city_b")
			if b == id {
				a, b = b, a
			}
			if a != id || Get(r, Key(73164, b)) == 0 || road.N("distance") <= 0 {
				continue
			}
			d := cost + road.N("distance")
			old, ok := distance[b]
			if !ok || d < old {
				distance[b] = d
				previous[b] = id
			}
		}
	}
	if _, ok := distance[to]; !ok {
		return nil, Deny("song automatic destination unreachable")
	}
	p := []int64{}
	for v := to; v != from; v = previous[v] {
		if v == 0 || len(p) > len(previous) {
			return nil, Deny("invalid song automatic path")
		}
		p = append(p, v)
	}
	for a, b := 0, len(p)-1; a < b; a, b = a+1, b-1 {
		p[a], p[b] = p[b], p[a]
	}
	return p, nil
}
func (e *Engine) songAutoLoop(r *storage.Role, line int64) ([]int64, error) {
	cities, err := songAutoCities(r, line)
	if err != nil {
		return nil, err
	}
	if len(cities) < 2 {
		return nil, Deny("song automatic route needs two cities")
	}
	out := []int64{cities[0]}
	for i, city := range cities {
		p, err := e.songAutoPath(r, city, cities[(i+1)%len(cities)])
		if err != nil {
			return nil, err
		}
		out = append(out, p...)
	}
	return out, nil
}
func songAutoStop(r *storage.Role, reason, now int64) {
	r.Set(54164, false)
	r.Set(63164, reason)
	r.Set(81164, now)
	r.Set(82164, false)
	r.Set(83164, false)
}
func songAutoResetReport(r *storage.Role) {
	for _, key := range []int64{56164, 57164, 58164, 59164, 60164, 66164, 63164, 81164} {
		r.Set(key, 0)
	}
	for key := range r.Attributes {
		var id int64 // report maps are numeric attribute keys
		for _, c := range key {
			if c < '0' || c > '9' {
				id = 0
				break
			}
			id = id*10 + int64(c-'0')
		}
		if id%100000 == 64164 || id%100000 == 65164 || id%100000 == 77164 {
			r.Set(id, 0)
		}
	}
}

func (e *Engine) SongAutoRun(r *storage.Role, op string, line int64, autoMode bool, path []int64) (any, error) {
	c := songAutoClone(r)
	out, err := e.songAutoRun(c, op, line, autoMode, path)
	if err != nil {
		return nil, err
	}
	*r = *c
	return out, nil
}
func (e *Engine) songAutoRun(r *storage.Role, op string, line int64, autoMode bool, path []int64) (any, error) {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil, Deny("song module locked")
	}
	if err := e.SongRefresh(r); err != nil {
		return nil, err
	}
	if op == "seeAutoResult" {
		if Get(r, 54164) != 0 {
			return nil, Deny("song auto result still running")
		}
		songAutoResetReport(r)
		return map[string]any{}, nil
	}
	if op == "stopAutoRunning" || (op == "setAutoRunning" && line == 0 && !autoMode) {
		songAutoStop(r, 0, e.Sec())
		return map[string]any{}, nil
	}
	assistant := op == "assistantAutoRun"
	if assistant {
		row := e.Config.Get("ButlerFun", 17)
		if row == nil {
			return nil, Deny("song assistant trading unavailable")
		}
		if err := e.Require(r, row["unlock_con"], 0); err != nil {
			return nil, err
		}
	}
	if op == "setAutoRunning" || assistant {
		if Get(r, Key(2004, 5913)) == 0 || !e.SongPrivilegeActive(r) {
			return nil, Deny("song automatic trading locked or privilege expired")
		}
		if Get(r, 54164) != 0 {
			if !assistant || Get(r, 75164) != line || (Get(r, 79164) == 0) != autoMode {
				return nil, Deny("song automatic trading already active")
			}
		} else {
			if !autoMode {
				if e.Config.Get("SongAutoLine", line) == nil {
					return nil, Deny("song auto line unavailable")
				}
				if _, err := e.songAutoLoop(r, line); err != nil {
					return nil, err
				}
			}
			if autoMode && line != 0 {
				return nil, Deny("song automatic selection has no custom line")
			}
			songAutoResetReport(r)
			r.Set(54164, true)
			r.Set(75164, line)
			r.Set(78164, line)
			r.Set(79164, !autoMode)
			r.Set(80164, e.Sec())
			r.Set(82164, false)
			r.Set(83164, false)
			r.Set(62164, false)
		}
		if !assistant {
			return map[string]any{}, nil
		}
	} else if op != "autoTick" {
		return nil, Deny("unknown song automatic operation")
	}
	if Get(r, 79164) != 0 {
		expected, err := e.songAutoLoop(r, Get(r, 75164))
		if err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(expected, path) {
			return nil, Deny("song automatic path differs from saved route")
		}
	} else if len(path) != 0 {
		return nil, Deny("song automatic selection takes no path")
	}
	out := &SongAutoResult{ExtAwardList: []SongAutoAward{}}
	if Get(r, 54164) == 0 {
		out.StopReason = Get(r, 63164)
		return out, nil
	}
	if !e.SongPrivilegeActive(r) {
		songAutoStop(r, 8, e.Sec())
		out.StopReason = 8
		return out, nil
	}
	if Get(r, Key(2004, 5913)) == 0 {
		songAutoStop(r, 11, e.Sec())
		out.StopReason = 11
		return out, nil
	}
	// Bound catch-up work while preserving every committed journey. Subsequent
	// ticks continue at the stored arrival clock, never minting offline trips.
	clock := e.Sec()
	for step := 0; step < 32 && Get(r, 54164) != 0; step++ {
		if Get(r, 6164) != 0 {
			end := Get(r, 3164) + Get(r, 4164)
			if end > e.Sec() && assistant {
				reserve := max(int64(0), Get(r, 13161)) * 3600
				energy := Get(r, Key(13005, 154000)) - reserve
				unit := e.Config.Constants.N("SONG_DYNASTY_SPEED_TIME")
				if unit <= 0 {
					return nil, Deny("song energy unit unavailable")
				}
				count := min(max(int64(0), energy), (end-e.Sec()+unit-1)/unit)
				if count > 0 {
					before := Get(r, 3164)
					_, err := e.songAutoTravel(r, "speedUp", nil, count)
					if err != nil {
						return nil, err
					}
					delta := before - Get(r, 3164)
					out.SpeedSec += delta
					if err = songCounter(r, 58164, delta); err != nil {
						return nil, err
					}
					end = Get(r, 3164) + Get(r, 4164)
				}
				if end > e.Sec() {
					songAutoStop(r, 6, e.Sec())
					out.StopReason = 6
					break
				}
			}
			if end > e.Sec() {
				break
			}
			clock = end
			distance := state(r)["song:trip:distance"]
			x, err := e.songAutoTravel(r, "arriveCity", nil, 0)
			if err != nil {
				return nil, err
			}
			arrival := x.(*SongArrival)
			for i, attr := range arrival.AwardData.IDs {
				item := attr / 100000
				if songRankItem(item) >= 0 {
					n := arrival.AwardData.Counts[i]
					out.ExtAwardList = append(out.ExtAwardList, SongAutoAward{Tid: item, Count: n})
					if err = songCounter(r, Key(77164, item), n); err != nil {
						return nil, err
					}
				}
			}
			out.ArriveCount++
			if err = songCounter(r, 57164, 1); err != nil {
				return nil, err
			}
			if err = songCounter(r, 56164, distance); err != nil {
				return nil, err
			}
			if err = songCounter(r, 66164, arrival.RepairCost); err != nil {
				return nil, err
			}
			for _, v := range arrival.CityDividendList {
				out.Dividend += v.Money
				if err = songCounter(r, Key(65164, v.City), v.Money); err != nil {
					return nil, err
				}
			}
		}
		if expiry := Get(r, Key(1096, 5)); Get(r, Key(2096, 5)) == 0 && clock >= expiry {
			songAutoStop(r, 8, e.Sec())
			out.StopReason = 8
			break
		}
		// Each stop executes real sales and purchases. Unaffordable/unsellable
		// entries are skipped; accepted entries retain their actual accounting.
		profit, err := e.songAutoTrade(r)
		if err != nil {
			return nil, err
		}
		out.Profit += profit
		if profit > 0 && Get(r, 60164) > songSafeMax-profit || profit < 0 && Get(r, 60164) < -songSafeMax-profit {
			return nil, Deny("song automatic profit overflow")
		}
		r.Set(60164, Get(r, 60164)+profit)
		p, reason, err := e.songAutoNext(r)
		if err != nil {
			return nil, err
		}
		if reason != 0 {
			songAutoStop(r, reason, e.Sec())
			out.StopReason = reason
			break
		}
		// Departure is backdated only to a real saved arrival during catch-up.
		copyEngine := *e
		copyEngine.Now = func() time.Time { return time.Unix(clock, 0) }
		_, err = copyEngine.songAutoTravel(r, "moveToCity", p, 0)
		if err != nil {
			if !IsRefusal(err) {
				return nil, err
			}
			songAutoStop(r, 3, e.Sec())
			out.StopReason = 3
			break
		}
		if !assistant && Get(r, 3164)+Get(r, 4164) > e.Sec() {
			break
		}
		if assistant {
			clock = e.Sec()
		}
	}
	return out, nil
}
func (e *Engine) songAutoTravel(r *storage.Role, op string, path []int64, count int64) (any, error) {
	running := Get(r, 54164)
	r.Set(54164, false)
	out, err := e.SongTravel(r, op, path, count)
	r.Set(54164, running != 0)
	return out, err
}
func (e *Engine) songAutoTrade(r *storage.Role) (int64, error) {
	running := Get(r, 54164)
	r.Set(54164, false)
	defer func() { r.Set(54164, running != 0) }()
	var profit int64
	for _, row := range e.Config.Tables["SongGoodsSell"] {
		if row.N("city") != Get(r, 2164) {
			continue
		}
		n := Get(r, Key(13005, row.N("item")))
		if n <= 0 {
			continue
		}
		x, err := e.SongTrade(r, true, []int64{row.N("tid")}, []int64{n})
		if err != nil {
			if IsRefusal(err) {
				continue
			}
			return 0, err
		}
		sale := x.(*SongSale)
		profit += sale.TotalPrice - sale.BaseCost
		if sale.Bargain {
			if err := songCounter(r, 59164, 1); err != nil {
				return 0, err
			}
		}
	}
	if Get(r, 62164) != 0 {
		city := Get(r, 2164)
		before := Get(r, Key(9164, city))
		for step := 0; step < 100; step++ {
			if _, err := e.SongDevelopment(r, "invest", gameconfig.Row{"tid": city, "value": int64(1)}); err != nil {
				if !IsRefusal(err) {
					return 0, err
				}
				break
			}
		}
		if err := songCounter(r, Key(64164, city), Get(r, Key(9164, city))-before); err != nil {
			return 0, err
		}
	}
	rows := append([]gameconfig.Row{}, e.Config.Tables["SongGoodsBuy"]...)
	sort.SliceStable(rows, func(i, j int) bool {
		return e.Config.Get("Item", rows[i].N("item")).N("quality") > e.Config.Get("Item", rows[j].N("item")).N("quality")
	})
	for _, row := range rows {
		if row.N("city") != Get(r, 2164) {
			continue
		}
		n := Get(r, Key(76164, Get(r, 75164)*10000+row.N("tid")))
		if Get(r, 79164) == 0 {
			effects, err := e.songMarketEffects(r)
			if err != nil {
				return 0, err
			}
			price, err := e.songBuyPrice(row, effects)
			if err != nil {
				return 0, err
			}
			car, err := e.SongCarAttributes(r)
			if err != nil {
				return 0, err
			}
			heavy := e.Config.Get("SongGoodsBase", row.N("item")).N("heavy")
			if price <= 0 || heavy <= 0 {
				continue
			}
			n = min(Get(r, Key(13005, 154002))/price, max(int64(0), car.Heavy-Get(r, 11164))/heavy)
			if Get(r, Key(2004, 5914)) == 0 {
				limit, err := songFloorProduct(row.N("buy_limit"), 1000+effects[Key(6316, e.Config.Get("SongCity", Get(r, 2164)).N("area"))], 1000)
				if err != nil {
					return 0, err
				}
				n = min(n, limit-Get(r, Key(17164, row.N("tid"))))
			}
		}
		if n <= 0 {
			continue
		}
		if _, err := e.SongTrade(r, false, []int64{row.N("tid")}, []int64{min(n, 1000000)}); err != nil && !IsRefusal(err) {
			return 0, err
		}
	}
	return profit, nil
}
func (e *Engine) songAutoNext(r *storage.Role) ([]int64, int64, error) {
	current := Get(r, 2164)
	if Get(r, 79164) != 0 {
		cities, err := songAutoCities(r, Get(r, 75164))
		if err != nil {
			return nil, 0, err
		}
		if len(cities) < 2 {
			return nil, 12, nil
		}
		target := cities[0]
		for i, c := range cities {
			if c == current {
				target = cities[(i+1)%len(cities)]
				break
			}
		}
		p, err := e.songAutoPath(r, current, target)
		return p, 0, err
	}
	// Automatic selection uses actual held cargo and positive configured gross
	// margin, then shortest distance. This deterministic policy is local.
	values, err := e.songMarketEffects(r)
	if err != nil {
		return nil, 0, err
	}
	best := int64(0)
	var selected []int64
	for _, city := range e.Config.Tables["SongCity"] {
		id := city.N("tid")
		if id == current || Get(r, Key(73164, id)) == 0 {
			continue
		}
		var gain int64
		for _, row := range e.Config.Tables["SongGoodsSell"] {
			if row.N("city") != id {
				continue
			}
			item := row.N("item")
			n := Get(r, Key(13005, item))
			if n <= 0 {
				continue
			}
			price, err := e.songSellPrice(row, values, 0)
			if err != nil {
				return nil, 0, err
			}
			gain += price*n - Get(r, Key(31164, item))
		}
		if gain <= best {
			continue
		}
		p, err := e.songAutoPath(r, current, id)
		if err != nil {
			continue
		}
		selected, best = p, gain
	}
	if len(selected) == 0 {
		return nil, 5, nil
	}
	return selected, 0, nil
}
