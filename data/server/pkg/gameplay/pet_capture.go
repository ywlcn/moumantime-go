package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type PetCapture struct {
	TID   int64 `json:"tid" msgpack:"tid"`
	Pet   int64 `json:"pet" msgpack:"pet"`
	First bool  `json:"first" msgpack:"first"`
	Full  bool  `json:"full" msgpack:"full"`
}

// Simulation policy: original table weights, independent draws, one luck per
// draw, no undocumented opening/hidden pity. Ads use the existing free local mode.
func (e *Engine) CatchPets(r *storage.Role, count int64, ad bool) ([]PetCapture, error) {
	if Get(r, Key(2004, 970)) == 0 || (count != 1 && count != e.Config.Constants.N("PET_BATCH_COUNT")) || count < 1 || count > 10 {
		return nil, Deny("pet capture unavailable")
	}
	if count > 1 && Get(r, Key(2004, 976)) == 0 {
		return nil, Deny("batch pet capture locked")
	}
	wish := Get(r, 5071)
	if (ad || Get(r, 12071) > 0) && wish == 0 {
		return nil, Deny("select pet wish first")
	}
	if wish != 0 {
		p := e.Config.Get("Pet", wish)
		if p == nil || p.B("holy") || p.B("pool_ban") || p.N("quality") != e.Config.Constants.N("PET_WISH_QUALITY") {
			return nil, Deny("invalid saved pet wish")
		}
	}
	if Get(r, 31071) > 9007199254740991-count || Get(r, 12071) > 9007199254740991-count {
		return nil, Deny("pet capture counters overflow")
	}
	day := (e.Sec() + 28800) / 86400
	ads := Get(r, 9071)
	if (Get(r, 8071)+28800)/86400 < day {
		ads = 0
	}
	if ad {
		if count != 1 || ads >= e.Config.Constants.N("PET_AD_COUNT") {
			return nil, Deny("pet daily free capture limit")
		}
	} else if err := Spend(r, e.Config.Constants.N("PET_BUY_ITEM"), count); err != nil {
		return nil, err
	}
	pool := []gameconfig.Row{}
	total := int64(0)
	for _, row := range e.Config.Tables["PetRandom"] {
		if row.N("weight") <= 0 {
			continue
		}
		if id := row.N("pet"); id != 0 {
			p := e.Config.Get("Pet", id)
			if p == nil || p.B("holy") || p.B("pool_ban") {
				continue
			}
		}
		if row.N("weight") > 9007199254740991-total {
			return nil, Deny("pet draw weight overflow")
		}
		pool = append(pool, row)
		total += row.N("weight")
	}
	if total <= 0 {
		return nil, Deny("empty pet capture pool")
	}
	results := make([]PetCapture, 0, count)
	for i := int64(0); i < count; i++ {
		roll, err := randomBelow(total)
		if err != nil {
			return nil, err
		}
		var chosen gameconfig.Row
		for _, row := range pool {
			roll -= row.N("weight")
			if roll < 0 {
				chosen = row
				break
			}
		}
		id := chosen.N("pet")
		result := PetCapture{TID: chosen.N("tid"), Pet: id}
		if id != 0 {
			if wish != 0 && e.Config.Get("Pet", id).N("quality") == e.Config.Constants.N("PET_WISH_QUALITY") {
				n := Get(r, 6071) + 1
				if n >= e.Config.Constants.N("PET_WISH_REFRESH_COUNT") {
					id = wish
					result.Pet = id
					n = 0
				}
				r.Set(6071, n)
			}
			result.First = Get(r, Key(1071, id)) == 0
			maximum, err := e.petMaxStar(id)
			if err != nil {
				return nil, err
			}
			result.Full = !result.First && Get(r, Key(3071, id)) >= maximum
			if err := e.Grant(r, NewAward(), id, 1); err != nil {
				return nil, err
			}
		} else if err := e.Grant(r, NewAward(), chosen.N("award_item"), chosen.N("award_count")); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	r.Set(31071, Get(r, 31071)+count)
	if ad {
		r.Set(8071, e.Sec())
		r.Set(9071, ads+1)
	} else {
		r.Set(12071, Get(r, 12071)+count)
	}
	return results, nil
}
