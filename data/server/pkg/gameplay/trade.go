package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type TradeCityIncome struct {
	CityID int64 `json:"cityId" msgpack:"cityId"`
	Copper int64 `json:"copper" msgpack:"copper"`
}
type TradeCardRecord struct {
	Time       int64 `json:"time" msgpack:"time"`
	ResTid     int64 `json:"resTid" msgpack:"resTid"`
	GrantCount int64 `json:"grantCount" msgpack:"grantCount"`
	CostCount  int64 `json:"costCount" msgpack:"costCount"`
}
type TradeState struct {
	Round         map[int64]int64
	Pending       map[int64]int64
	RoundOrders   map[int64]int64
	PendingOrders map[int64]int64
	Counts        map[int64]int64
	Records       []TradeCardRecord
}

func (e *Engine) tradeLevel(r *storage.Role) int64 {
	var n int64
	for _, b := range e.Config.Tables["TradeBuild"] {
		if c := Get(r, Key(3126, b.N("tid"))); c > 0 {
			n += (c + 1) % 1000
		}
	}
	return n
}
func (e *Engine) tradeNext(r *storage.Role, city int64) (chapter, mission int64) {
	chapter = Get(r, Key(3126, city))
	if chapter == 0 {
		return city * 10000, 0
	}
	chapter++
	for i := int64(1); i < 100; i++ {
		id := chapter*100 + i
		if e.Config.Get("TradeMission", id) == nil {
			break
		}
		if id > Get(r, Key(2126, city)) {
			return chapter, id
		}
	}
	return chapter, 0
}
func (e *Engine) tradeProduction(r *storage.Role, item int64) (float64, error) {
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") == 2 && b.N("res_tid") == item && Get(r, Key(3020, b.N("tid"))) > 0 {
			p, err := e.productionProps(r, b.N("tid"))
			return p[213], err
		}
	}
	return 0, nil
}
func (e *Engine) tradeChapterReady(r *storage.Role, row gameconfig.Row) error {
	if row == nil || e.Config.Get("Leader", Get(r, 5001)).N("leader_age") < row.N("age") {
		return Deny("trade chapter age requirement")
	}
	items, counts := row.A("item_list"), row.A("count_list")
	if len(items) != len(counts) {
		return Deny("invalid trade chapter configuration")
	}
	var ready int64
	for i, item := range items {
		p, err := e.tradeProduction(r, gameconfig.Number(item))
		if err != nil {
			return err
		}
		if p >= float64(gameconfig.Number(counts[i])) {
			ready++
		}
	}
	if ready < row.N("count") {
		return Deny("trade production requirement")
	}
	return nil
}
func (e *Engine) tradePredecessor(r *storage.Role, city int64) error {
	b := e.Config.Get("TradeBuild", city)
	if b == nil || city == 999 {
		return Deny("invalid trade city")
	}
	p := b.N("pre")
	if p != 999 && p != 0 && (Get(r, Key(1126, p)) == 0 || e.Config.Get("TradeChapter", Get(r, Key(3126, p))+1) != nil) {
		return Deny("previous trade city incomplete")
	}
	return nil
}
func (e *Engine) tradeIncome(r *storage.Role) (map[int64]int64, map[int64]int64, int64, error) {
	lo, hi := map[int64]int64{}, map[int64]int64{}
	var duration int64
	bonus, err := e.fixedPropertyBonus(r, 15)
	if err != nil {
		return nil, nil, 0, err
	}
	rate := 1 + bonus/1000
	if Get(r, 13074) == -1 {
		rate *= 1 + float64(e.Config.Constants.N("TRADE_POT_RATE"))/1000
	}
	for _, b := range e.Config.Tables["TradeBuild"] {
		id := b.N("tid")
		if id == 999 || Get(r, Key(1126, id)) == 0 {
			continue
		}
		c := e.Config.Get("TradeChapter", Get(r, Key(3126, id)))
		if c == nil || len(c.A("copper_rate")) != 2 {
			return nil, nil, 0, Deny("trade city income configuration unavailable")
		}
		base := float64(c.N("copper")) * rate
		a := math.Floor(base * (1 + float64(gameconfig.Number(c.A("copper_rate")[0]))/1000))
		z := math.Floor(base * (1 + float64(gameconfig.Number(c.A("copper_rate")[1]))/1000))
		if a < 0 || z < a || z > 9e13 {
			return nil, nil, 0, Deny("trade income exceeds safe range")
		}
		lo[id], hi[id] = int64(a), int64(z)
		duration = max(duration, 2*b.N("duration"))
	}
	return lo, hi, duration, nil
}
func (e *Engine) tradeStart(r *storage.Role, t *TradeState, at int64) error {
	if Get(r, 17126) > 0 {
		return nil
	}
	limit := e.Config.Constants.N("TRADE_SETTLE_COUNT")
	if Get(r, 13074) == -1 {
		limit += e.Config.Constants.N("TRADE_SETTLE_LIMIT_ADD")
	}
	if Get(r, 10126) >= limit {
		return nil
	}
	lo, hi, duration, err := e.tradeIncome(r)
	if err != nil {
		return err
	}
	if duration <= 0 {
		return nil
	}
	maxIncome, err := e.fixedPropertyBonus(r, 118)
	if err != nil {
		return err
	}
	t.Round = map[int64]int64{}
	t.RoundOrders = map[int64]int64{}
	var endCity int64
	for _, b := range e.Config.Tables["TradeBuild"] {
		id := b.N("tid")
		a, ok := lo[id]
		if !ok {
			continue
		}
		// Local deterministic settlement uses the midpoint of the original range.
		value := a + (hi[id]-a)/2
		if maxIncome > 0 {
			value = hi[id]
		}
		t.Round[id] = value
		t.RoundOrders[id] = e.Config.Get("TradeChapter", Get(r, Key(3126, id))).N("trade")
		endCity = id
		for _, base := range []int64{13126, 14126} {
			r.Set(Key(base, id), fmt.Sprintf("100011=%d|110121=%d", value, t.RoundOrders[id]))
		}
		r.Set(Key(27126, id), b.N("duration"))
	}
	r.Set(16126, at)
	r.Set(17126, at+duration)
	r.Set(18126, endCity)
	r.Set(9126, 0)
	return nil
}
func (e *Engine) tradeSettle(r *storage.Role, t *TradeState) error {
	return e.tradeSettleBoundary(r, t, false)
}

// A source change preserves already-started rounds but defers a round whose
// start is exactly now until the source change is committed to this transaction.
func (e *Engine) tradeSettleBoundary(r *storage.Role, t *TradeState, deferNow bool) error {
	for i := 0; i < 16 && Get(r, 17126) > 0 && e.Sec() >= Get(r, 17126); i++ {
		end := Get(r, 17126)
		elapsed := end - Get(r, 16126)
		for id, value := range t.Round {
			if value < 0 || t.Pending[id] > 9e14-value {
				return Deny("trade pending reward exceeds safe range")
			}
			t.Pending[id] += value
			t.PendingOrders[id] += t.RoundOrders[id]
			t.Counts[id]++
			r.Set(Key(12126, id), fmt.Sprintf("100011=%d|110121=%d", t.Pending[id], t.PendingOrders[id]))
			r.Set(Key(11126, id), t.Counts[id])
		}
		r.Set(10126, Get(r, 10126)+1)
		r.Set(22126, Get(r, 22126)+1)
		r.Set(23126, Get(r, 23126)+elapsed)
		r.Set(17126, 0)
		r.Set(16126, 0)
		t.Round = map[int64]int64{}
		if deferNow && end == e.Sec() {
			break
		}
		if err := e.tradeStart(r, t, end); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) Trade(r *storage.Role, op string, args map[string]any) (any, error) {
	if Get(r, Key(2004, 998)) == 0 {
		return nil, Deny("trade locked")
	}
	t, err := readPrivate[TradeState](r, "trade")
	if err != nil {
		return nil, err
	}
	if t.Round == nil {
		t.Round = map[int64]int64{}
	}
	if t.Pending == nil {
		t.Pending = map[int64]int64{}
	}
	if t.Counts == nil {
		t.Counts = map[int64]int64{}
	}
	if t.RoundOrders == nil {
		t.RoundOrders = map[int64]int64{}
	}
	if t.PendingOrders == nil {
		t.PendingOrders = map[int64]int64{}
	}
	if t.Records == nil {
		t.Records = []TradeCardRecord{}
	}
	// Accrue elapsed rounds before changing cities, chapter levels or bonuses;
	// a new unlock must not increase rewards for time that already elapsed.
	if err = e.tradeSettleBoundary(r, &t, op == "settleBeforeWonder"); err != nil {
		return nil, err
	}
	id, count := gameconfig.Number(args["tid"]), gameconfig.Number(args["count"])
	var out any = map[string]any{}
	switch op {
	case "settleBeforeWonder":
		// Internal build boundary: do not open an idle/current-time round yet.
	case "chapter":
		if err = e.tradePredecessor(r, id); err != nil {
			return nil, err
		}
		chapter, mission := e.tradeNext(r, id)
		if mission != 0 || (chapter != id*10000 && Get(r, Key(1126, id)) == 0) {
			return nil, Deny("complete trade missions first")
		}
		row := e.Config.Get("TradeChapter", chapter)
		if err = e.tradeChapterReady(r, row); err != nil {
			return nil, err
		}
		a := NewAward()
		if err = e.grantLists(r, a, row.A("award_item"), row.A("award_count")); err != nil {
			return nil, err
		}
		r.Set(Key(3126, id), chapter)
		out = a
	case "unlockBuild":
		if err = e.tradePredecessor(r, id); err != nil {
			return nil, err
		}
		if Get(r, Key(1126, id)) > 0 {
			return nil, Deny("trade city already unlocked")
		}
		for _, con := range e.Config.Get("TradeBuild", id).A("trade_cons") {
			if err = e.Require(r, con, 0); err != nil {
				return nil, err
			}
		}
		r.Set(Key(1126, id), true)
		r.Set(Key(1126, 999), true)
	case "mission":
		if Get(r, Key(1126, id)) == 0 {
			return nil, Deny("trade city locked")
		}
		_, mission := e.tradeNext(r, id)
		row := e.Config.Get("TradeMission", mission)
		if row == nil {
			return nil, Deny("no trade mission")
		}
		item, cost := row.N("cost_item"), row.N("cost_count")
		if Get(r, Key(13005, item)) < cost && Get(r, 46126) > 0 {
			prod, err := e.tradeProduction(r, item)
			if err != nil {
				return nil, err
			}
			seconds := gameconfig.Number(e.Config.Get("Item", 110178).A("effect_param")[0])
			yield := math.Floor(prod * float64(seconds))
			if yield <= 0 || yield > 9e14 {
				return nil, Deny("work card yield unavailable")
			}
			needed := int64(math.Ceil(float64(cost-Get(r, Key(13005, item))) / yield))
			if needed > Get(r, 47126) {
				return nil, Deny("insufficient stashed work cards")
			}
			amount := yield * float64(needed)
			if amount > 9e14 {
				return nil, Deny("work card amount exceeds safe range")
			}
			if err = e.Grant(r, NewAward(), item, int64(amount)); err != nil {
				return nil, err
			}
			r.Set(47126, Get(r, 47126)-needed)
			t.Records = append([]TradeCardRecord{{e.Sec(), item, int64(amount), needed}}, t.Records...)
			limit := int(e.Config.Constants.N("TRADE_WORK_CARD_RECORD_NUM"))
			if len(t.Records) > limit {
				t.Records = t.Records[:limit]
			}
		}
		if err = Spend(r, item, cost); err != nil {
			return nil, err
		}
		a := NewAward()
		reward, rewardErr := e.fixedValue(r, 27, row.N("award_count"))
		if rewardErr != nil {
			return nil, rewardErr
		}
		if err = e.Grant(r, a, 100011, reward); err != nil {
			return nil, err
		}
		r.Set(Key(2126, id), mission)
		r.Set(Key(24126, id), Get(r, Key(24126, id))+1)
		out = a
	case "unlockProduct":
		row := e.Config.Get("TradeProduct", id)
		if row == nil || Get(r, Key(5126, id)) > 0 {
			return nil, Deny("trade product unavailable")
		}
		if err = e.Require(r, row["unlock_cons"], 0); err != nil {
			return nil, err
		}
		r.Set(Key(5126, id), true)
	case "gainAchieveAward":
		row := e.Config.Get("TradeAchieve", id)
		if row == nil || Get(r, Key(4126, id)) > 0 || Get(r, Key(1126, row.N("build"))) == 0 {
			return nil, Deny("trade achievement unavailable")
		}
		if err = e.Require(r, row["unlock_cons"], 0); err != nil {
			return nil, err
		}
		a := NewAward()
		if err = e.grantLists(r, a, row.A("award_item"), row.A("award_count")); err != nil {
			return nil, err
		}
		r.Set(Key(4126, id), true)
		out = a
	case "setAutoUseWorkCard":
		enabled, ok := args["enable"].(bool)
		if !ok {
			return nil, Deny("invalid work card preference")
		}
		r.Set(46126, enabled)
	case "stashWorkCard", "backStashWorkCard":
		if count < 1 || count > 1000000 {
			return nil, Deny("invalid work card count")
		}
		if op == "stashWorkCard" {
			if Get(r, 47126) > 1000000-count {
				return nil, Deny("work card stash limit")
			}
			if err = Spend(r, 110178, count); err != nil {
				return nil, err
			}
			r.Set(47126, Get(r, 47126)+count)
		} else {
			if count > Get(r, 47126) {
				return nil, Deny("insufficient stashed work cards")
			}
			a := NewAward()
			if err = e.Grant(r, a, 110178, count); err != nil {
				return nil, err
			}
			r.Set(47126, Get(r, 47126)-count)
			out = a
		}
	case "getUseWorkCardRecord":
		out = map[string]any{"recordList": t.Records}
	case "getcoin", "instantGrant":
		lo, hi, duration, err := e.tradeIncome(r)
		if err != nil {
			return nil, err
		}
		var minCoin, maxCoin int64
		for id, a := range lo {
			minCoin += a
			maxCoin += hi[id]
		}
		if op == "getcoin" {
			out = map[string]any{"coinMin": minCoin, "coinMax": maxCoin, "roundMinutes": float64(duration) / 60}
			break
		}
		kind := gameconfig.Number(args["type"])
		// The client count picker tops out at MaxBatchUseItemCount, which is 100000.
		if duration <= 0 || (kind != 0 && kind != 1) || count < 1 || count > 100000 || e.tradeLevel(r) < e.Config.Constants.N("TRADE_INSTANT_UNLOCK_TOTAL_LV") {
			return nil, Deny("instant trade unavailable")
		}
		items := e.Config.Constants.A("TRADE_ACCELERATE_ITEM")
		if err = e.MainlineDerived(r); err != nil {
			return nil, err
		}
		if err = Spend(r, gameconfig.Number(items[kind]), count); err != nil {
			return nil, err
		}
		minutes := e.Config.Constants.N("TRADE_FREE_GRANT_MINUTES")
		if kind == 1 {
			minutes = e.Config.Constants.N("TRADE_URGENT_GRANT_MINUTES")
		}
		maximum, err := e.fixedPropertyBonus(r, 118)
		if err != nil {
			return nil, err
		}
		a := NewAward()
		cities := []TradeCityIncome{}
		var totalCopper int64
		for _, b := range e.Config.Tables["TradeBuild"] {
			id := b.N("tid")
			v, ok := lo[id]
			if !ok {
				continue
			}
			value := float64(v + (hi[id]-v)/2)
			if maximum > 0 {
				value = float64(hi[id])
			}
			value = math.Floor(value * float64(minutes*60*count) / float64(duration))
			// Same ceiling Grant accepts, so a 100000 batch of a legal 10000 batch still fits.
			if value < 0 || value > 9007199254740991-float64(totalCopper) {
				return nil, Deny("instant trade reward exceeds safe range")
			}
			totalCopper += int64(value)
			cities = append(cities, TradeCityIncome{id, int64(value)})
		}
		if err = e.Grant(r, a, 100011, totalCopper); err != nil {
			return nil, err
		}
		if kind == 1 {
			if err = e.Grant(r, a, 110121, e.Config.Constants.N("TRADE_URGENT_GRANT_PIWEN")*count); err != nil {
				return nil, err
			}
		}
		out = map[string]any{"award": a, "cityCoinList": cities}
	case "trade", "settle", "settleAward":
		if err = e.tradeSettle(r, &t); err != nil {
			return nil, err
		}
		if op == "settleAward" {
			if Get(r, 10126) == 0 {
				return nil, Deny("no settled trade rewards")
			}
			a := NewAward()
			var totalCopper int64
			var totalOrders int64
			for id, value := range t.Pending {
				if value < 0 || value > 900000000000000-totalCopper {
					return nil, Deny("settled trade reward exceeds safe range")
				}
				totalCopper += value
				totalOrders += t.PendingOrders[id]
				r.Set(Key(12126, id), "")
				r.Set(Key(11126, id), 0)
			}
			if err = e.Grant(r, a, 100011, totalCopper); err != nil {
				return nil, err
			}
			if err = e.Grant(r, a, 110121, totalOrders); err != nil {
				return nil, err
			}
			t.Pending = map[int64]int64{}
			t.PendingOrders = map[int64]int64{}
			t.Counts = map[int64]int64{}
			r.Set(10126, 0)
			r.Set(35126, Get(r, 35126)+1)
			out = a
		}
		if err = e.tradeStart(r, &t, e.Sec()); err != nil {
			return nil, err
		}
	default:
		return nil, Deny("unknown trade operation")
	}
	if err = writePrivate(r, "trade", &t); err != nil {
		return nil, err
	}
	return out, nil
}
