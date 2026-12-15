package gameplay

import (
	"crypto/rand"
	"math"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func egyptRandom(n int64) (int64, error) {
	if n <= 0 {
		return 0, Deny("empty Egypt random table")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}

func (e *Engine) PrayEgypt(r *storage.Role, count int64, assistant bool) (any, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	if count != 1 && count != e.Config.Constants.N("TEMPLE_PRAY_BATCH_COUNT") {
		return nil, Deny("invalid Egypt prayer count")
	}
	if count > 1 && Get(r, 14113) < e.Config.Constants.N("TEMPLE_PRAY_BATCH_UNLOCK_COUNT") {
		return nil, Deny("Egypt batch prayer locked")
	}
	day := (e.Sec() + 28800) / 86400
	if r.State["egypt:pray:day"] != day {
		r.State["egypt:pray:day"] = day
		r.State["egypt:pray:daily"] = 0
	}
	if r.State["egypt:pray:daily"]+count > e.Config.Constants.N("TEMPLE_PRAY_DAILY_LIMIT_COUNT") {
		return nil, Deny("Egypt daily prayer limit")
	}
	if err := Spend(r, e.Config.Constants.N("EGYPT_PRAY_ITEM"), e.Config.Constants.N("EGYPT_PRAY_COST")*count); err != nil {
		return nil, err
	}
	results := []any{}
	for n := int64(0); n < count; n++ {
		next := Get(r, 14113) + 1
		var row gameconfig.Row
		counts, forced := e.Config.Constants.A("EGYPT_PRAY_COUNT"), e.Config.Constants.A("EGYPT_PRAY_RESULT")
		for i, v := range counts {
			if gameconfig.Number(v) == next && i < len(forced) {
				row = e.Config.Get("EgyptGodsPray", gameconfig.Number(forced[i]))
				break
			}
		}
		if row == nil {
			var total int64
			for _, r := range e.Config.Tables["EgyptGodsPray"] {
				total += r.N("weight")
			}
			pick, err := egyptRandom(total)
			if err != nil {
				return nil, err
			}
			for _, r := range e.Config.Tables["EgyptGodsPray"] {
				pick -= r.N("weight")
				if pick < 0 {
					row = r
					break
				}
			}
		}
		if row == nil || len(row.A("random_list")) > 0 {
			return nil, Deny("unsupported Egypt prayer table")
		}
		if err := e.egyptGrantArrays(r, NewAward(), row.A("faith_award"), row.A("faith_count")); err != nil {
			return nil, err
		}
		a := NewAward()
		if row.N("award_item") > 0 && row.N("award_count") > 0 {
			if err := e.Grant(r, a, row.N("award_item"), row.N("award_count")); err != nil {
				return nil, err
			}
		}
		// Original server resource selection was unavailable. Choose uniformly among
		// actually producing unlocked resources, granting the configured duration.
		candidates := []gameconfig.Row{}
		for _, b := range e.Config.Tables["EgyptBuild"] {
			if b.N("type") == 102 && Get(r, Key(20113, b.N("tid"))) > 0 {
				p, err := e.EgyptProps(r, b.N("tid"))
				if err != nil {
					return nil, err
				}
				if p[415] > 0 {
					candidates = append(candidates, b)
				}
			}
		}
		randomItem, randomCount := int64(0), int64(0)
		if len(candidates) > 0 {
			index, err := egyptRandom(int64(len(candidates)))
			if err != nil {
				return nil, err
			}
			b := candidates[index]
			p, err := e.EgyptProps(r, b.N("tid"))
			if err != nil {
				return nil, err
			}
			amount := math.Ceil(p[415] * float64(row.N("random_duration")))
			if amount < 0 || amount > 9e15 {
				return nil, Deny("Egypt prayer resource overflow")
			}
			randomItem, randomCount = b.N("res_tid"), int64(amount)
			if randomCount > 0 {
				if err = e.Grant(r, a, randomItem, randomCount); err != nil {
					return nil, err
				}
			}
		}
		results = append(results, map[string]any{"tid": row.N("tid"), "award": a, "randomItem": randomItem, "randomCount": randomCount})
		r.Set(14113, next)
	}
	r.State["egypt:pray:daily"] += count
	return map[string]any{"resultList": results}, e.EgyptSync(r)
}

func (e *Engine) UnlockEgyptGod(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptGod", id)
	if row == nil {
		return Deny("unknown Egypt god")
	}
	if Get(r, Key(13113, id)) > 0 {
		return nil
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	if err := e.validateEgyptSkills(row.A("skills"), nil); err != nil {
		return err
	}
	r.Set(Key(13113, id), 1)
	return e.EgyptSync(r)
}

func (e *Engine) LevelEgyptGod(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptGod", id)
	lv := Get(r, Key(13113, id))
	if row == nil || lv < 1 || lv >= row.N("max_lv") {
		return Deny("Egypt god cannot upgrade")
	}
	cost, err := e.CurveValue(row.N("cost_count"), lv)
	if err != nil {
		return err
	}
	if err = Spend(r, row.N("cost"), cost); err != nil {
		return err
	}
	r.Set(Key(13113, id), lv+1)
	return e.EgyptSync(r)
}
