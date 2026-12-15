package gameplay

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"io"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const wonderReceiptKey = "wonder:visits:v1"

type wonderReceipt struct {
	ID, Day, Level, Start, End, People, Local, Foreign, Cost, Popularity int64
	IDs, Counts                                                          []int64
	Claimed                                                              bool
}
type wonderVisits struct {
	Next    int64
	Active  *wonderReceipt
	History []wonderReceipt
}

func number(v any) int64 { return gameconfig.Number(v) }

type wonderRNG struct{ r io.Reader }

func newWonderRNG() *wonderRNG { return &wonderRNG{bufio.NewReaderSize(rand.Reader, 32768)} }
func (w *wonderRNG) below(n int64) (int64, error) {
	if n <= 0 {
		return 0, Deny("invalid random range")
	}
	bound := uint64(n)
	threshold := -bound % bound
	for {
		var b [8]byte
		if _, err := io.ReadFull(w.r, b[:]); err != nil {
			return 0, err
		}
		v := binary.LittleEndian.Uint64(b[:])
		if v >= threshold {
			return int64(v % bound), nil
		}
	}
}

// Local UTC+8 calendar; never cancels or auto-grants an outstanding receipt.
func (e *Engine) WonderProject(r *storage.Role) error {
	if Get(r, Key(2004, 157)) == 0 {
		return nil
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["wonder:day"]; !ok {
		state(r)["wonder:day"] = day
	} else if day > old {
		state(r)["wonder:day"] = day
		r.Set(10095, 0)
	}
	v, err := readPrivate[wonderVisits](r, wonderReceiptKey)
	if err != nil {
		return err
	}
	if v.Active != nil && !v.Active.Claimed {
		r.Set(11095, v.Active.End)
		r.Set(12095, v.Active.People)
		r.Set(20095, Get(r, 13095) == 0 && e.Sec() >= v.Active.End)
	} else {
		r.Set(11095, 0)
		r.Set(12095, 0)
		r.Set(20095, false)
	}
	return nil
}
func (e *Engine) wonderLevel(r *storage.Role) gameconfig.Row {
	for _, row := range e.Config.Tables["WonderPopularityLv"] {
		if row.N("popularity_lv") == Get(r, 7095) {
			return row
		}
	}
	return nil
}
func (e *Engine) wonderCanLevel(r *storage.Role) (bool, error) {
	row := e.wonderLevel(r)
	if row == nil {
		return false, Deny("wonder level missing")
	}
	next := false
	for _, x := range e.Config.Tables["WonderPopularityLv"] {
		if x.N("popularity_lv") == Get(r, 7095)+1 {
			next = true
		}
	}
	if !next {
		return false, nil
	}
	if len(row.A("cons")) == 0 {
		return false, Deny("missing wonder popularity conditions")
	}
	for _, con := range row.A("cons") {
		ok, err := e.Check(r, con, 0)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}
func (e *Engine) wonderStart(r *storage.Role, v *wonderVisits, rng *wonderRNG) error {
	if Get(r, Key(2004, 157)) == 0 {
		return Deny("wonder locked")
	}
	if v.Active != nil {
		return Deny("wonder visit already active")
	}
	ready, err := e.wonderCanLevel(r)
	if err != nil {
		return err
	}
	if ready {
		return Deny("upgrade wonder popularity first")
	}
	count := Get(r, 10095)
	limit := e.Config.Constants.N("WONDER_DAILY_VISIT_COUNT")
	costs := e.Config.Constants.A("WONDER_VISIT_COST_COUNT")
	if count < 0 || count >= limit || len(costs) == 0 {
		return Deny("wonder daily limit")
	}
	cost := number(costs[min(count, int64(len(costs)-1))])
	if cost < 0 || Get(r, Key(13005, e.Config.Constants.N("WONDER_VISIT_COST_ITEM"))) < cost {
		return Deny("insufficient wonder visit cost")
	}
	row := e.wonderLevel(r)
	if row == nil || row.N("foreigner_trans") != 1 {
		return Deny("unverified foreign visitor conversion")
	}
	lo, hi, rate := row.N("visit_people_min"), row.N("visit_people_max"), row.N("local_people_rate")
	if lo <= 0 || hi < lo || hi > 1000000 || rate < 0 || rate > 1000 {
		return Deny("invalid wonder visitor bounds")
	}
	roll, err := rng.below(hi - lo + 1)
	if err != nil {
		return err
	}
	people, err := e.fixedValue(r, 38, lo+roll)
	if err != nil {
		return err
	}
	if people <= 0 || people > 2000000 {
		return Deny("wonder visitor processing limit")
	}
	local := int64(math.Floor(float64(people*rate)/1000 + .5))
	foreign := people - local
	ids, counts, weights := row.A("local_people_reward"), row.A("local_people_reward_count"), row.A("local_people_reward_weight")
	if len(ids) == 0 || len(ids) != len(counts) || len(ids) != len(weights) {
		return Deny("invalid wonder reward weights")
	}
	total := int64(0)
	for i, raw := range weights {
		w := number(raw)
		if w < 0 || w > 1000000 || number(counts[i]) < 0 || e.Config.Get("Item", number(ids[i])) == nil {
			return Deny("invalid wonder reward")
		}
		total += w
	}
	if total <= 0 {
		return Deny("empty wonder reward pool")
	}
	sums := map[int64]int64{}
	order := []int64{}
	add := func(id, n int64) error {
		if n < 0 || sums[id] > 9007199254740991-n {
			return Deny("wonder reward overflow")
		}
		if _, ok := sums[id]; !ok {
			order = append(order, id)
		}
		sums[id] += n
		return nil
	}
	for i := int64(0); i < local; i++ {
		pick, er := rng.below(total)
		if er != nil {
			return er
		}
		for j, w := range weights {
			if pick < number(w) {
				if er = add(number(ids[j]), number(counts[j])); er != nil {
					return er
				}
				break
			}
			pick -= number(w)
		}
	}
	if err = add(100000, foreign); err != nil {
		return err
	}
	if err = add(e.Config.Constants.N("WONDER_VISIT_REWARD_ITEM"), e.Config.Constants.N("WONDER_VISIT_REWARD_COUNT")); err != nil {
		return err
	}
	popularity, err := e.fixedValue(r, 30, e.Config.Constants.N("WONDER_VISIT_ADD_POPULARITY"))
	if err != nil {
		return err
	}
	seconds := e.Config.Constants.N("WONDER_VISIT_TIME")
	if seconds <= 0 || seconds > 86400 {
		return Deny("invalid wonder duration")
	}
	if err = Spend(r, e.Config.Constants.N("WONDER_VISIT_COST_ITEM"), cost); err != nil {
		return err
	}
	v.Next++
	a := &wonderReceipt{ID: v.Next, Day: (e.Sec() + 28800) / 86400, Level: Get(r, 7095), Start: e.Sec(), End: e.Sec() + seconds, People: people, Local: local, Foreign: foreign, Cost: cost, Popularity: popularity, IDs: order}
	for _, id := range order {
		a.Counts = append(a.Counts, sums[id])
	}
	v.Active = a
	r.Set(10095, count+1)
	r.Set(15095, Get(r, 15095)+1)
	r.Set(11095, a.End)
	r.Set(12095, people)
	return nil
}
func (e *Engine) wonderClaim(r *storage.Role, v *wonderVisits, a *Award, early bool) error {
	x := v.Active
	if x == nil || x.Claimed {
		return Deny("no wonder visit receipt")
	}
	if !early && e.Sec() < x.End {
		return Deny("wonder visit unfinished")
	}
	if len(x.IDs) == 0 || len(x.IDs) != len(x.Counts) || x.Foreign != x.People-x.Local {
		return Deny("invalid persisted wonder receipt")
	}
	for i, id := range x.IDs {
		if err := e.Grant(r, a, id, x.Counts[i]); err != nil {
			return err
		}
	}
	if x.Popularity < 0 || Get(r, 6095) > 9007199254740991-x.Popularity {
		return Deny("wonder popularity overflow")
	}
	r.Set(6095, Get(r, 6095)+x.Popularity)
	r.Set(8095, max(Get(r, 8095), x.People))
	r.Set(13095, Get(r, 13095)+1)
	x.Claimed = true
	v.History = append(v.History, *x)
	if len(v.History) > 100 {
		v.History = v.History[len(v.History)-100:]
	}
	v.Active = nil
	r.Set(11095, 0)
	r.Set(12095, 0)
	r.Set(20095, false)
	return nil
}
func (e *Engine) WonderVisit(r *storage.Role, op string, n int64) (any, error) {
	if Get(r, Key(2004, 157)) == 0 {
		return nil, Deny("wonder locked")
	}
	if err := e.WonderProject(r); err != nil {
		return nil, err
	}
	v, err := readPrivate[wonderVisits](r, wonderReceiptKey)
	if err != nil {
		return nil, err
	}
	a := NewAward()
	rng := newWonderRNG()
	switch op {
	case "startVisit":
		err = e.wonderStart(r, &v, rng)
	case "finishVisit":
		err = e.wonderClaim(r, &v, a, false)
	case "startBatchVisit":
		if n < 1 || n > e.Config.Constants.N("WONDER_DAILY_VISIT_COUNT") {
			return nil, Deny("invalid wonder batch count")
		}
		if Get(r, Key(2004, 8001)) == 0 {
			return nil, Deny("assistant locked")
		}
		f := e.Config.Get("ButlerFun", 20)
		if f == nil {
			return nil, Deny("wonder assistant unavailable")
		}
		for _, c := range []any{f["unlock_con"], e.Config.Get("ButlerType", 4)["unlock_con"]} {
			if err = e.Require(r, c, 0); err != nil {
				return nil, err
			}
		}
		started := Get(r, Key(6161, e.Config.Constants.N("ASSISTANT_VERSION")))
		if !(Get(r, 1025) > 0 && Get(r, 1025) >= e.Sec() || started > 0 && started+e.Config.Constants.N("ASSISTANT_TRY_TIME") > e.Sec()) {
			return nil, Deny("assistant card or trial inactive")
		}
		done := int64(0)
		if v.Active != nil {
			if err = e.wonderClaim(r, &v, a, true); err != nil {
				return nil, err
			}
			done++
		}
		for done < n {
			if Get(r, 10095) < 0 {
				return nil, Deny("invalid wonder daily count")
			}
			ready, er := e.wonderCanLevel(r)
			if er != nil {
				return nil, er
			}
			if ready || Get(r, 10095) >= e.Config.Constants.N("WONDER_DAILY_VISIT_COUNT") {
				break
			}
			costs := e.Config.Constants.A("WONDER_VISIT_COST_COUNT")
			if len(costs) == 0 {
				return nil, Deny("missing wonder costs")
			}
			cost := number(costs[min(Get(r, 10095), int64(len(costs)-1))])
			if cost > Get(r, Key(13005, e.Config.Constants.N("WONDER_VISIT_COST_ITEM"))) {
				break
			}
			if err = e.wonderStart(r, &v, rng); err != nil {
				return nil, err
			}
			if err = e.wonderClaim(r, &v, a, true); err != nil {
				return nil, err
			}
			done++
		}
		if done == 0 {
			return nil, Deny("no wonder visit available")
		}
	default:
		return nil, Deny("unknown wonder visit operation")
	}
	if err != nil {
		return nil, err
	}
	if err = writePrivate(r, wonderReceiptKey, v); err != nil {
		return nil, err
	}
	if op == "startVisit" {
		return map[string]any{}, nil
	}
	return map[string]any{"awardData": a}, nil
}
