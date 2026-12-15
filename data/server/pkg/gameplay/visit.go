package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Client expandAward: pack type 1 uses weights; type 2 is uniform.
func (e *Engine) DrawPack(r *storage.Role, a *Award, id int64, depth int) error {
	if depth > 16 {
		return Deny("reward pack nesting limit")
	}
	pack := e.Config.Get("AwardPack", id)
	if pack == nil {
		return Deny("unknown reward pack")
	}
	if pack.N("type") == 3 {
		for _, raw := range pack.A("list") {
			row := e.Config.Get("AwardItem", gameconfig.Number(raw))
			if row == nil || row.N("count") < 1 || row.N("count") > 9007199254740991 || row.N("max_count") > row.N("count") {
				return Deny("invalid fixed reward")
			}
			if e.Config.Get("AwardPack", row.N("item")) != nil {
				if row.N("count") > 1000 {
					return Deny("nested fixed reward limit")
				}
				for i := int64(0); i < row.N("count"); i++ {
					if err := e.DrawPack(r, a, row.N("item"), depth+1); err != nil {
						return err
					}
				}
			} else if err := e.Grant(r, a, row.N("item"), row.N("count")); err != nil {
				return err
			}
		}
		return nil
	}
	candidates := []gameconfig.Row{}
	weights := []int64{}
	total := int64(0)
	for _, raw := range pack.A("list") {
		row := e.Config.Get("AwardItem", gameconfig.Number(raw))
		if row == nil {
			return Deny("invalid award row")
		}
		weight := row.N("weight")
		if pack.N("type") == 2 {
			weight = 1
		} else if pack.N("type") != 1 {
			return Deny("unsupported award pack type")
		}
		if weight < 0 || total > 9007199254740991-weight {
			return Deny("invalid award weight")
		}
		if weight == 0 {
			continue
		}
		candidates = append(candidates, row)
		weights = append(weights, weight)
		total += weight
	}
	if total <= 0 {
		return Deny("empty reward pool")
	}
	pick, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		return err
	}
	n := pick.Int64()
	var selected gameconfig.Row
	for i, w := range weights {
		if n < w {
			selected = candidates[i]
			break
		}
		n -= w
	}
	count := selected.N("count")
	upper := selected.N("max_count")
	if upper > count {
		roll, err := rand.Int(rand.Reader, big.NewInt(upper-count+1))
		if err != nil {
			return err
		}
		count += roll.Int64()
	}
	if count < 1 || count > 9007199254740991 {
		return Deny("invalid reward quantity")
	}
	item := selected.N("item")
	if e.Config.Get("AwardPack", item) != nil {
		if count > 1000 {
			return Deny("nested reward pack limit")
		}
		for i := int64(0); i < count; i++ {
			if err := e.DrawPack(r, a, item, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := e.Grant(r, a, item, count); err != nil {
		return err
	}
	return e.SystemRedPacketProduce(r, selected.N("system_red_packet"), item, count)
}
func (e *Engine) GiantVisit(r *storage.Role, chapter, count int64, free bool) (*Award, error) {
	cfg := e.Config.Get("GiantVisitChapter", chapter)
	if cfg == nil || Get(r, Key(2004, 139)) == 0 {
		return nil, Deny("giant visit locked")
	}
	if count != e.Config.Constants.N("GIANT_VISIT_SINGLE_COUNT") && count != e.Config.Constants.N("GIANT_VISIT_BATCH_COUNT") {
		return nil, Deny("invalid visit count")
	}
	for _, con := range cfg.A("unlock_cons") {
		if err := e.Require(r, con, 0); err != nil {
			return nil, err
		}
	}
	if free && count != 1 {
		return nil, Deny("free visit must be single")
	}
	if (Get(r, Key(8092, chapter))+28800)/86400 != (e.Sec()+28800)/86400 {
		r.Set(Key(2092, chapter), 0)
		r.Set(Key(4092, chapter), 0)
	}
	if Get(r, Key(2092, chapter))+count > e.Config.Constants.N("GIANT_VISIT_DAILY_LIMIT_COUNT") {
		return nil, Deny("daily visit limit")
	}
	if free {
		if Get(r, Key(4092, chapter))+count > e.Config.Constants.N("GIANT_VISIT_DAILY_FREE_COUNT") {
			return nil, Deny("free visits exhausted")
		}
	} else if err := Spend(r, cfg.N("cost_item"), count*e.Config.Constants.N("GIANT_VISIT_COST_ITEM_COUNT")); err != nil {
		return nil, err
	}
	var pool gameconfig.Row
	for _, row := range e.Config.Tables["GiantVisit"] {
		if row.N("chapter") == chapter && row.N("age") == Get(r, 1007) {
			pool = row
			break
		}
	}
	if pool == nil {
		return nil, Deny("visit pool unavailable")
	}
	award := NewAward()
	for i := int64(0); i < count; i++ {
		total := Get(r, Key(3092, chapter)) + 1
		guarantee := Get(r, Key(5092, chapter)) + 1
		pack := pool.N("award")
		last := int64(0)
		for _, g := range e.Config.Tables["GiantVisitGuarantee"] {
			if g.N("chapter") != chapter {
				continue
			}
			last = max(last, g.N("visit_count"))
			if g.N("visit_count") == guarantee {
				pack = g.N("award")
			}
		}
		for _, g := range e.Config.Tables["GiantVisitFakeRandom"] {
			if g.N("chapter") == chapter && g.N("visit_count") == total {
				pack = g.N("award")
			}
		}
		if err := e.DrawPack(r, award, pack, 0); err != nil {
			return nil, err
		}
		if last > 0 && guarantee == last {
			guarantee = 0
		}
		r.Set(Key(5092, chapter), guarantee)
		r.Set(Key(3092, chapter), total)
	}
	r.Set(1092, Get(r, 1092)+count)
	r.Set(Key(2092, chapter), Get(r, Key(2092, chapter))+count)
	r.Set(Key(8092, chapter), e.Sec())
	if free {
		r.Set(Key(4092, chapter), Get(r, Key(4092, chapter))+count)
	}
	return award, nil
}
