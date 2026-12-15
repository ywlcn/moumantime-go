package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) houseDrawReward(r *storage.Role, a *Award, chapter gameconfig.Row, count int64) error {
	period := int64(0)
	for _, p := range e.Config.Tables["HouseProtect"] {
		period = max(period, p.N("tid"))
	}
	if period <= 0 || count%period != 0 {
		return e.DrawPack(r, a, chapter.N("award"), 0)
	}
	// Client desc: each completed cycle guarantees a quality-5 whole furniture.
	// Preserve relative configured weights among eligible whole-item rewards.
	rows := []gameconfig.Row{}
	total := int64(0)
	for _, raw := range e.Config.Get("AwardPack", chapter.N("award")).A("list") {
		row := e.Config.Get("AwardItem", gameconfig.Number(raw))
		item := e.Config.Get("Item", row.N("item"))
		f := e.Config.Get("HouseItem", row.N("item"))
		if item.N("quality") == 5 && item.N("type") == 61 && f != nil && f.N("banType") == 0 && row.N("weight") > 0 {
			rows = append(rows, row)
			total += row.N("weight")
		}
	}
	if total <= 0 {
		return Deny("house guarantee pool unavailable")
	}
	roll, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		return err
	}
	n := roll.Int64()
	for _, row := range rows {
		if n < row.N("weight") {
			return e.Grant(r, a, row.N("item"), 1)
		}
		n -= row.N("weight")
	}
	return Deny("house guarantee selection failed")
}

func (e *Engine) GiantStarUpAll(r *storage.Role, ids []int64) error {
	if len(ids) == 0 || len(ids) > 200 {
		return Deny("invalid giant list")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] || e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 {
			return Deny("invalid or duplicate giant")
		}
		seen[id] = true
	}
	for _, id := range ids {
		for step := 0; step < 1000; step++ {
			star := Get(r, Key(8022, id))
			if star >= e.Config.Constants.N("GIANT_MAX_STAR") {
				break
			}
			effect := e.giantEffect(r, id)
			cost := int64(0)
			for _, row := range e.Config.Tables["GiantStarAdd"] {
				if row.N("quality") == effect.N("quality") && row.N("star") == star {
					cost = row.N("debris_count")
					break
				}
			}
			if cost <= 0 {
				return Deny("missing giant star cost")
			}
			if Get(r, Key(13005, e.Config.Get("Giant", id).N("debris"))) < cost {
				break
			}
			if err := e.GiantStarUp(r, id, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) SaveGameplayPreference(r *storage.Role, id, value int64) error {
	base, tid := id%100000, id/100000
	switch base {
	case 10030, 12030, 14030, 17030:
		if tid != 0 || Get(r, Key(2004, 10)) == 0 || value < 0 || value > 1 {
			return Deny("invalid mission preference")
		}
	case 17300:
		if tid != 0 || value < 0 || value > 1 || (value == 1 && Get(r, 11300) < e.Config.Constants.N("HOUSE_SKIP_BATCH_ANIM")) {
			return Deny("house animation preference locked")
		}
	case 12300, 14300, 13300:
		row := e.Config.Get("HouseChapter", tid)
		if row == nil || Get(r, Key(2004, 6120)) == 0 {
			return Deny("invalid house chapter")
		}
		if base == 13300 {
			valid := value == 0 || value == row.N("cost_item")
			for _, raw := range row.A("other_item") {
				if gameconfig.Number(raw) == value {
					valid = true
				}
			}
			if !valid {
				return Deny("invalid house currency")
			}
		} else {
			threshold := e.Config.Constants.N("HOUSE_BATCH_DRAW")
			if base == 14300 {
				threshold = e.Config.Constants.N("HOUSE_SKIP_ANIM")
			}
			if value < 0 || value > 1 || (value == 1 && Get(r, Key(8300, tid)) < threshold) {
				return Deny("house preference locked")
			}
		}
	default:
		return Deny("unsupported gameplay preference")
	}
	r.Set(id, value)
	return nil
}
