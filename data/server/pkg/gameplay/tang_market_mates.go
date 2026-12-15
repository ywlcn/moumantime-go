package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) tangMateAccrue(r *storage.Role) error {
	cap := e.Config.Constants.N("TANG_MARKET_PROFIT_MAX_SECOND")
	for _, pos := range e.Config.Tables["TangMarketAppoint"] {
		mate := Get(r, Key(33135, pos.N("tid")))
		if mate == 0 {
			continue
		}
		row := e.Config.Get("Mate", mate)
		if row == nil || Get(r, Key(1023, mate)) == 0 {
			return Deny("invalid tang market appointee")
		}
		key := fmt.Sprintf("tang:mate-clock:%d", mate)
		last := state(r)[key]
		now := e.Sec()
		if last == 0 {
			state(r)[key] = now
			r.Set(Key(21135, mate), now)
			r.Set(Key(17135, mate), now)
			continue
		}
		if now <= last {
			continue
		}
		elapsed := min(now-last, max(int64(0), cap-state(r)[fmt.Sprintf("tang:mate-seconds:%d", mate)]))
		base, err := e.CurveValue(row.N("tang_art_exp_config"), Get(r, Key(12023, mate)))
		if err != nil {
			return err
		}
		var bonus int64
		market := pos.N("market")
		for _, part := range e.Config.Tables["TangMarketPart"] {
			if part.N("build") == market && Get(r, Key(1135, market)) >= part.N("unlock_lv") {
				bonus += part.N("mate_exp_ratio")
			}
		}
		rate, err := songFloorProduct(base, 1000+bonus, 1000)
		if err != nil {
			return err
		}
		fix := int64(1000)
		if !pos.B("main") {
			fix = e.tangMarketLevel("TangMarketBuildLv", market, Get(r, Key(1135, market))).N("ext_exp_value")
		}
		rate, err = songFloorProduct(rate, fix, 1000)
		if err != nil {
			return err
		}
		remainder := fmt.Sprintf("tang:mate-remainder:%d", mate)
		product, err := songFloorProduct(rate, elapsed, 1)
		if err != nil || product > songSafeMax-state(r)[remainder] {
			return Deny("tang mate experience overflow")
		}
		n := product + state(r)[remainder]
		if err = songCounter(r, Key(15135, mate), n/3600); err != nil {
			return err
		}
		state(r)[remainder] = n % 3600
		state(r)[fmt.Sprintf("tang:mate-seconds:%d", mate)] += elapsed
		state(r)[key] = now
	}
	return nil
}

type TangMateSettlement struct {
	Tid    int64 `json:"tid" msgpack:"tid"`
	Market int64 `json:"market" msgpack:"market"`
	Count  int64 `json:"count" msgpack:"count"`
	Time   int64 `json:"time" msgpack:"time"`
}

func (e *Engine) tangMateSettle(r *storage.Role, out *TangMarketSettlement) error {
	for _, pos := range e.Config.Tables["TangMarketAppoint"] {
		mate := Get(r, Key(33135, pos.N("tid")))
		if mate == 0 {
			continue
		}
		count := Get(r, Key(15135, mate))
		if count > 0 {
			if err := songCounter(r, Key(14023, mate), count); err != nil {
				return err
			}
			out.MateInfoL = append(out.MateInfoL, TangMateSettlement{mate, pos.N("market"), count, state(r)[fmt.Sprintf("tang:mate-seconds:%d", mate)]})
		}
		r.Set(Key(15135, mate), 0)
		r.Set(Key(21135, mate), e.Sec())
		r.Set(Key(17135, mate), e.Sec())
		state(r)[fmt.Sprintf("tang:mate-seconds:%d", mate)] = 0
	}
	return nil
}
func (e *Engine) TangMarketAppoint(r *storage.Role, positions, mates []int64) (any, error) {
	if Get(r, Key(2004, 3150)) == 0 || len(positions) == 0 || len(positions) != len(mates) || len(positions) > len(e.Config.Tables["TangMarketAppoint"]) {
		return nil, Deny("invalid tang market appointment")
	}
	c := songAutoClone(r)
	seenPos, seenMate := map[int64]bool{}, map[int64]bool{}
	for i, id := range positions {
		pos := e.Config.Get("TangMarketAppoint", id)
		mate := mates[i]
		if pos == nil || seenPos[id] || Get(c, Key(1135, pos.N("market"))) == 0 || mate < 0 {
			return nil, Deny("invalid tang market position")
		}
		if err := e.Require(c, pos["unlock_con"], 0); err != nil {
			return nil, err
		}
		if mate > 0 && (seenMate[mate] || e.Config.Get("Mate", mate) == nil || Get(c, Key(1023, mate)) == 0) {
			return nil, Deny("tang market mate not owned or duplicated")
		}
		seenPos[id] = true
		if mate > 0 {
			seenMate[mate] = true
		}
	}
	out, err := e.tangMarketFoundation(c, "settleAppoint", 0)
	if err != nil {
		return nil, err
	}
	// Clear both sides before assigning so swaps are atomic and never duplicate.
	for i, id := range positions {
		old := Get(c, Key(33135, id))
		if old > 0 {
			c.Set(Key(34135, old), 0)
		}
		c.Set(Key(33135, id), 0)
		if mate := mates[i]; mate > 0 {
			oldPos := Get(c, Key(34135, mate))
			if oldPos > 0 {
				c.Set(Key(33135, oldPos), 0)
			}
			c.Set(Key(34135, mate), 0)
		}
	}
	for i, id := range positions {
		mate := mates[i]
		if mate > 0 {
			c.Set(Key(33135, id), mate)
			c.Set(Key(34135, mate), id)
			state(c)[fmt.Sprintf("tang:mate-clock:%d", mate)] = e.Sec()
			c.Set(Key(21135, mate), e.Sec())
			c.Set(Key(17135, mate), e.Sec())
		}
	}
	*r = *c
	return out, nil
}
