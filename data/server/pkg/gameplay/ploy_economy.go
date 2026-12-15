package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const PloyEconomyKey = "ploy:economy"

type PloyEconomyState struct {
	Tid                int64 `json:"tid" msgpack:"tid"`
	UseCount           int64 `json:"useCount" msgpack:"useCount"`
	NextRecoverTime    int64 `json:"nextRecoverTime" msgpack:"nextRecoverTime"`
	MaxCount           int64 `json:"maxCount" msgpack:"maxCount"`
	RecoverSec         int64 `json:"recoverSec" msgpack:"recoverSec"`
	MythProgress       int64 `json:"mythProgress" msgpack:"mythProgress"`
	MythNeedUseCount   int64 `json:"mythNeedUseCount" msgpack:"mythNeedUseCount"`
	PendingRewardCount int64 `json:"pendingRewardCount" msgpack:"pendingRewardCount"`
}
type PloyEconomyResult struct {
	State *PloyEconomyState `json:"state" msgpack:"state"`
	Award *Award            `json:"award" msgpack:"award"`
}
type ployEconomyStates map[int64]*PloyEconomyState

func (e *Engine) ployEconomyRows(r *storage.Role, id int64) (gameconfig.Row, gameconfig.Row, error) {
	level := Get(r, Key(16122, id))
	row := e.ployMythLevel(id, level)
	if !e.ployMythUnlocked(r, id) || e.ployMythType(id) != 2 || level < 1 || row == nil || len(row.A("fightLv")) != 3 {
		return nil, nil, Deny("economic mythic strategy not owned")
	}
	find := func(table string, level int64) gameconfig.Row {
		for _, v := range e.Config.Tables[table] {
			if v.N("ploy") == id && v.N("skillLv") == level {
				return v
			}
		}
		return nil
	}
	active := find("EconomyPloyActiveSkill", gameconfig.Number(row.A("fightLv")[0]))
	myth := find("EconomyPloyMythSkill", gameconfig.Number(row.A("fightLv")[2]))
	if active == nil || myth == nil || active.N("maxCount") < 1 || active.N("recoverSec") < 1 || active.N("effectSec") < 1 || myth.N("needUseCount") < 1 {
		return nil, nil, Deny("economic strategy configuration unavailable")
	}
	return active, myth, nil
}
func (e *Engine) ployEconomyPrepare(r *storage.Role, all ployEconomyStates, id int64) (*PloyEconomyState, gameconfig.Row, gameconfig.Row, error) {
	active, myth, err := e.ployEconomyRows(r, id)
	if err != nil {
		return nil, nil, nil, err
	}
	s := all[id]
	if s == nil {
		s = &PloyEconomyState{Tid: id, UseCount: min(active.N("initialCount"), active.N("maxCount"))}
		all[id] = s
	}
	if s.UseCount < 0 || s.PendingRewardCount < 0 || s.PendingRewardCount > 1000000 || s.MythProgress < 0 || s.NextRecoverTime < 0 {
		return nil, nil, nil, Deny("invalid persisted economic strategy state")
	}
	// Recover using the previous cadence before applying an upgraded configuration.
	if s.MaxCount > 0 && s.RecoverSec > 0 && s.NextRecoverTime > 0 && e.Sec() >= s.NextRecoverTime {
		n := 1 + (e.Sec()-s.NextRecoverTime)/s.RecoverSec
		s.UseCount = min(s.MaxCount, s.UseCount+n)
		if s.UseCount >= s.MaxCount {
			s.NextRecoverTime = 0
		} else {
			s.NextRecoverTime += n * s.RecoverSec
		}
	}
	s.MaxCount, s.RecoverSec, s.MythNeedUseCount = active.N("maxCount"), active.N("recoverSec"), myth.N("needUseCount")
	s.UseCount = min(s.UseCount, s.MaxCount)
	if s.UseCount == s.MaxCount {
		s.NextRecoverTime = 0
	} else if s.NextRecoverTime == 0 {
		s.NextRecoverTime = e.Sec() + s.RecoverSec
	}
	return s, active, myth, nil
}
func ployEconomyRead(r *storage.Role) (ployEconomyStates, error) {
	all, err := readPrivate[ployEconomyStates](r, PloyEconomyKey)
	if all == nil {
		all = ployEconomyStates{}
	}
	return all, err
}
func (e *Engine) ployEconomyWrite(r *storage.Role, all ployEconomyStates) error {
	before := string(r.Data[PloyEconomyKey])
	if err := writePrivate(r, PloyEconomyKey, all); err != nil {
		return err
	}
	if string(r.Data[PloyEconomyKey]) != before {
		if Get(r, 24122) >= 9007199254740991 {
			return Deny("economic strategy revision overflow")
		}
		r.Set(24122, Get(r, 24122)+1)
	}
	return nil
}
func (e *Engine) PloyEconomyGetStates(r *storage.Role) ([]*PloyEconomyState, error) {
	if Get(r, Key(2004, 8033)) == 0 || Get(r, Key(2004, 5005)) == 0 {
		return nil, Deny("economic strategies locked")
	}
	all, err := ployEconomyRead(r)
	if err != nil {
		return nil, err
	}
	out := []*PloyEconomyState{}
	for _, row := range e.Config.Tables["Ploy"] {
		id := row.N("tid")
		if e.ployMythType(id) != 2 || Get(r, Key(16122, id)) < 1 {
			continue
		}
		s, _, _, err := e.ployEconomyPrepare(r, all, id)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, e.ployEconomyWrite(r, all)
}
func (e *Engine) PloyEconomyUse(r *storage.Role, id int64) (*PloyEconomyResult, error) {
	all, err := ployEconomyRead(r)
	if err != nil {
		return nil, err
	}
	s, active, _, err := e.ployEconomyPrepare(r, all, id)
	if err != nil {
		return nil, err
	}
	if s.UseCount < 1 || s.PendingRewardCount >= 1000000 {
		return nil, Deny("economic strategy charges unavailable")
	}
	a := NewAward()
	switch e.Config.Get("Ploy", id).N("childType") {
	case 4:
		err = e.ployEconomyProduction(r, a, active.N("effectSec"))
	case 5:
		changed := false
		for _, timer := range [][2]int64{{3012, 5012}, {2107, 5107}, {1311, 4311}} {
			if Get(r, timer[0]) > 0 && Get(r, timer[1]) > e.Sec() {
				r.Set(timer[1], max(e.Sec(), Get(r, timer[1])-active.N("effectSec")))
				changed = true
			}
		}
		if !changed {
			err = Deny("no research in progress")
		}
	case 6:
		err = e.ployEconomyMarket(r, a, active.N("effectSec"))
	default:
		err = Deny("unknown economic strategy theme")
	}
	if err != nil {
		return nil, err
	}
	s.UseCount--
	if s.NextRecoverTime == 0 {
		s.NextRecoverTime = e.Sec() + s.RecoverSec
	}
	s.MythProgress++
	if s.MythProgress >= s.MythNeedUseCount {
		s.PendingRewardCount += s.MythProgress / s.MythNeedUseCount
		s.MythProgress %= s.MythNeedUseCount
	}
	return &PloyEconomyResult{State: s, Award: a}, e.ployEconomyWrite(r, all)
}
func (e *Engine) PloyEconomyClaim(r *storage.Role, id int64) (*PloyEconomyResult, error) {
	all, err := ployEconomyRead(r)
	if err != nil {
		return nil, err
	}
	s, _, myth, err := e.ployEconomyPrepare(r, all, id)
	if err != nil {
		return nil, err
	}
	if s.PendingRewardCount < 1 || len(myth.A("rewardItem")) == 0 || len(myth.A("rewardItem")) != len(myth.A("rewardCount")) {
		return nil, Deny("economic mythic reward unavailable")
	}
	a := NewAward()
	for i, raw := range myth.A("rewardItem") {
		n := gameconfig.Number(myth.A("rewardCount")[i])
		if n < 1 || n > 9007199254740991/s.PendingRewardCount {
			return nil, Deny("economic mythic reward overflow")
		}
		if err := e.Grant(r, a, gameconfig.Number(raw), n*s.PendingRewardCount); err != nil {
			return nil, err
		}
	}
	s.PendingRewardCount = 0
	return &PloyEconomyResult{State: s, Award: a}, e.ployEconomyWrite(r, all)
}
func (e *Engine) ployEconomyProduction(r *storage.Role, a *Award, seconds int64) error {
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	productive := false
	for _, row := range e.Config.Tables["Build"] {
		id := row.N("tid")
		if row.N("type") != 2 || Get(r, Key(3020, id)) == 0 {
			continue
		}
		p, err := e.productionProps(r, id)
		if err != nil {
			return err
		}
		rate := math.Floor(p[213] * 1000)
		key := fmt.Sprintf("ploy:production-remainder:%d", id)
		if rate < 0 || rate > 9e12 || float64(seconds)*rate > float64(9000000000000000-state(r)[key]) {
			return Deny("economic production amount overflow")
		}
		amount := int64(rate)*seconds + state(r)[key]
		if amount > 0 {
			productive = true
		}
		if err := e.Grant(r, a, row.N("res_tid"), amount/1000); err != nil {
			return err
		}
		state(r)[key] = amount % 1000
	}
	if !productive {
		return Deny("no productive building for economic strategy")
	}
	return nil
}
func (e *Engine) ployEconomyMarket(r *storage.Role, a *Award, seconds int64) error {
	if Get(r, Key(2004, 990)) == 0 {
		return Deny("market locked")
	}
	total := int64(0)
	for _, row := range e.Config.Tables["Market"] {
		id := row.N("tid")
		if Get(r, Key(5074, id)) < 1 {
			continue
		}
		if row.N("time") < 1 {
			return Deny("invalid market sale interval")
		}
		if err := e.settleMarket(r, id); err != nil {
			return err
		}
		budget, sold, money := seconds/row.N("time"), int64(0), int64(0)
		for slot := int64(1); slot <= e.Config.Constants.N("MARKET_SLOT_LIMIT"); slot++ {
			key := id*100 + slot
			n := min(Get(r, Key(2074, key)), budget-sold)
			if n < 1 {
				continue
			}
			price := state(r)[fmt.Sprintf("market:price:%d", key)]
			if price <= 0 || n > 9007199254740991/price || money > 9007199254740991-price*n {
				return Deny("economic market price invalid or overflowing")
			}
			money += price * n
			sold += n
			r.Set(Key(2074, key), Get(r, Key(2074, key))-n)
		}
		if sold < 1 {
			continue
		}
		for _, counter := range []int64{Key(6074, id), Key(30074, id), 31074} {
			if Get(r, counter) > 9007199254740991-sold {
				return Deny("economic market counter overflow")
			}
			r.Set(counter, Get(r, counter)+sold)
		}
		if Get(r, 23074) > 9007199254740991-money {
			return Deny("economic market income overflow")
		}
		// Instant sales are paid now. Previously accrued unclaimed sales remain intact.
		r.Set(23074, Get(r, 23074)+money)
		r.Set(Key(1074, id), e.Sec())
		if err := e.Grant(r, a, 100011, money); err != nil {
			return err
		}
		total += sold
	}
	if total < 1 {
		return Deny("no stocked market goods for economic strategy")
	}
	return nil
}
