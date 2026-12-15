package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) UseItem(r *storage.Role, id, count int64, targets, counts []int64) (*Award, error) {
	item := e.Config.Get("Item", id)
	if item == nil || count < 1 || count > maxConsumableCount {
		return nil, Deny("invalid consumable count")
	}
	if limit := item.N("batch_use_limit"); limit > 0 && count > limit {
		return nil, Deny("consumable batch limit")
	}
	if item.N("effect") == 23 {
		return e.UseRuneStoneBag(r, id, count, targets, counts)
	}
	if id == 110271 && item.N("effect") == 25 {
		return e.UseEgyptStoneAdd(r, id, count, targets, counts)
	}
	if e.Config.Get("BoxReward", id) != nil {
		return e.OpenBox(r, id, count)
	}
	a := NewAward()
	params := item.A("effect_param")
	if len(params) == 0 {
		return nil, Deny("item has no use effect")
	}
	if err := e.SettleProduction(r); err != nil {
		return nil, err
	}
	if err := Spend(r, id, count); err != nil {
		return nil, err
	}
	switch item.N("effect") {
	case 9, 10, 14, 15, 16, 17:
		pool := []int64{}
		for _, g := range e.Config.Tables["Giant"] {
			if Get(r, Key(1022, g.N("tid"))) == 0 {
				continue
			}
			if item.N("effect") >= 16 && (len(params) < 2 || g.N("soldier_type") != gameconfig.Number(params[1])) {
				continue
			}
			pool = append(pool, g.N("tid"))
		}
		if len(pool) == 0 {
			return nil, Deny("no eligible giants")
		}
		chosen := map[int64]int64{}
		if item.N("effect") <= 10 {
			if len(targets) == 1 && len(counts) == 0 {
				counts = []int64{count}
			}
			if len(targets) == 0 || len(targets) != len(counts) {
				return nil, Deny("invalid giant allocation")
			}
			var total int64
			for i, g := range targets {
				if e.Config.Get("Giant", g) == nil || Get(r, Key(1022, g)) == 0 || counts[i] < 1 || counts[i] > count || chosen[g] > 0 {
					return nil, Deny("invalid giant target")
				}
				chosen[g] = counts[i]
				total += counts[i]
			}
			if total != count {
				return nil, Deny("consumable allocation mismatch")
			}
		} else {
			if len(targets) != 0 || len(counts) != 0 {
				return nil, Deny("random consumable cannot select target")
			}
			if count > maxRandomConsumableCount {
				return nil, Deny("consumable batch limit")
			}
			for i := int64(0); i < count; i++ {
				pick, err := randomBelow(int64(len(pool)))
				if err != nil {
					return nil, err
				}
				chosen[pool[pick]]++
			}
		}
		base := int64(10022)
		if item.N("effect") == 10 || item.N("effect") == 15 || item.N("effect") == 17 {
			base = 11022
		}
		value := gameconfig.Number(params[0])
		if value <= 0 || value > 9007199254740991/count {
			return nil, Deny("invalid giant item value")
		}
		for g, n := range chosen {
			key := Key(base, g)
			add := n * value
			if Get(r, key) > 9007199254740991-add {
				return nil, Deny("giant item overflow")
			}
			r.Set(key, Get(r, key)+add)
			a.IDs = append(a.IDs, key)
			a.Counts = append(a.Counts, add)
		}
	case 19:
		// The bag sends one entry per chosen resource. Counts must add up to
		// the cards spent. A single target with no counts still takes them all.
		if len(params) != 1 || len(targets) == 0 || (len(counts) > 0 && len(counts) != len(targets)) || (len(counts) == 0 && len(targets) != 1) {
			return nil, Deny("invalid work card target")
		}
		if len(counts) == 0 {
			counts = []int64{count}
		}
		seconds := gameconfig.Number(params[0])
		if seconds <= 0 {
			return nil, Deny("invalid work card")
		}
		var total int64
		seen := map[int64]bool{}
		yields := make([][2]int64, len(targets))
		for i, target := range targets {
			if counts[i] < 1 || counts[i] > 9007199254740991-total {
				return nil, Deny("invalid work card target")
			}
			total += counts[i]
			build := int64(0)
			if row := e.Config.Get("Build", target); row != nil && row.N("type") == 2 {
				build = target
			} else {
				for _, b := range e.Config.Tables["Build"] {
					if b.N("type") == 2 && b.N("res_tid") == target {
						build = b.N("tid")
						break
					}
				}
			}
			if build == 0 || seen[build] || Get(r, Key(3020, build)) == 0 {
				return nil, Deny("production building not unlocked")
			}
			seen[build] = true
			p, err := e.productionProps(r, build)
			if err != nil {
				return nil, err
			}
			amount := math.Floor(p[213] * float64(seconds) * float64(counts[i]))
			if amount <= 0 || amount > 9e14 {
				return nil, Deny("invalid work card yield")
			}
			yields[i] = [2]int64{e.Config.Get("Build", build).N("res_tid"), int64(amount)}
		}
		if total != count {
			return nil, Deny("consumable allocation mismatch")
		}
		for _, yield := range yields {
			if err := e.Grant(r, a, yield[0], yield[1]); err != nil {
				return nil, err
			}
		}
	case 20:
		if len(params) != 1 || len(targets) != 0 || (len(counts) > 0 && (len(counts) != 1 || counts[0] != count)) {
			return nil, Deny("invalid resource item")
		}
		builds := []int64{}
		for _, b := range e.Config.Tables["Build"] {
			if b.N("type") != 2 || Get(r, Key(3020, b.N("tid"))) == 0 {
				continue
			}
			p, err := e.productionProps(r, b.N("tid"))
			if err != nil {
				return nil, err
			}
			if p[213] > 0 {
				builds = append(builds, b.N("tid"))
			}
		}
		if len(builds) == 0 {
			return nil, Deny("production building not unlocked")
		}
		pick, err := randomBelow(int64(len(builds)))
		if err != nil {
			return nil, err
		}
		build := builds[pick]
		p, err := e.productionProps(r, build)
		if err != nil {
			return nil, err
		}
		amount := math.Floor(p[213] * float64(gameconfig.Number(params[0])) * float64(count))
		if amount <= 0 || amount > 9e14 {
			return nil, Deny("invalid work card yield")
		}
		if err := e.Grant(r, a, e.Config.Get("Build", build).N("res_tid"), int64(amount)); err != nil {
			return nil, err
		}
	case 8:
		if len(params) != 2 || len(targets) != 0 || len(counts) != 0 {
			return nil, Deny("invalid resource item")
		}
		n := gameconfig.Number(params[1])
		if n < 1 || n > 9007199254740991/count {
			return nil, Deny("invalid resource amount")
		}
		if err := e.Grant(r, a, gameconfig.Number(params[0]), n*count); err != nil {
			return nil, err
		}
	case 2, 5:
		if len(targets) != 0 || len(counts) != 0 {
			return nil, Deny("unexpected reward selection")
		}
		if count > maxRandomConsumableCount {
			return nil, Deny("consumable batch limit")
		}
		for i := int64(0); i < count; i++ {
			if err := e.DrawPack(r, a, gameconfig.Number(params[0]), 0); err != nil {
				return nil, err
			}
		}
	case 7:
		// Bag ItemSelect sends award-pack indexes in arg1 and per-index
		// quantities in arg2. oneKeyUse uses UseItems for the same effect.
		if len(params) != 1 || len(targets) == 0 || len(targets) != len(counts) {
			return nil, Deny("invalid selected reward")
		}
		pack := e.Config.Get("AwardPack", gameconfig.Number(params[0]))
		if pack == nil {
			return nil, Deny("selected reward out of range")
		}
		list := pack.A("list")
		var total int64
		for i, idx := range targets {
			if counts[i] < 1 || idx < 0 || idx >= int64(len(list)) {
				return nil, Deny("invalid selected reward")
			}
			if counts[i] > 9007199254740991-total {
				return nil, Deny("invalid selected reward")
			}
			total += counts[i]
		}
		if total != count {
			return nil, Deny("consumable allocation mismatch")
		}
		for i, idx := range targets {
			if err := e.grantSelectedPackReward(r, a, gameconfig.Number(list[idx]), counts[i]); err != nil {
				return nil, err
			}
		}
	default:
		return nil, Deny("consumable effect unavailable")
	}
	if err := e.WarBoxOpeningRecord(r, id, a); err != nil {
		return nil, err
	}
	return a, nil
}
