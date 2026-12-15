package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) petLuckVisible(r *storage.Role) bool {
	return Get(r, Key(2004, 6306)) > 0 && Get(r, 29063) > 0
}

func (e *Engine) petLuckPool(quality int64) []int64 {
	var ids []int64
	for _, row := range e.Config.Tables["Pet"] {
		if row.N("quality") == quality && !row.B("holy") && !row.B("pool_ban") {
			ids = append(ids, row.N("tid"))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// Local compatibility policy: configured quality weights, uniform sampling
// within each allowed quality, and a stable complete pool in revealed mode.
// The persisted list cannot be rerolled by retrying the request.
func (e *Engine) RefreshPetLuck(r *storage.Role) error {
	count, cost := e.Config.Constants.N("PET_LUCK_COUNT"), e.Config.Constants.N("PET_LUCK_NEED_NUM")
	if Get(r, Key(2004, 970)) == 0 || cost <= 0 || Get(r, 31071) < cost || count < 1 || count > 100 {
		return Deny("pet luck unavailable")
	}
	if Get(r, Key(16071, 0)) > 0 {
		return nil
	}
	stages, weights := e.Config.Constants.A("PET_LUCK_STAGE"), e.Config.Constants.A("PET_LUCK_STAGE_WEIGHT")
	if Get(r, 29063) > 0 {
		stages, weights = e.Config.Constants.A("PET_LUCK_STAGE_LIFE"), e.Config.Constants.A("PET_LUCK_STAGE_LIFE_WEIGHT")
	}
	if len(stages) == 0 || len(stages) != len(weights) {
		return Deny("invalid pet luck configuration")
	}
	pools := make([][]int64, len(stages))
	var total int64
	for i, stage := range stages {
		weight := gameconfig.Number(weights[i])
		pools[i] = e.petLuckPool(gameconfig.Number(stage))
		if len(pools[i]) == 0 || weight <= 0 || weight > 1000000-total {
			return Deny("invalid pet luck pool")
		}
		total += weight
	}
	var chosen []int64
	if e.petLuckVisible(r) {
		// Original UI displays seven positions when Mod6306 and the card are active.
		if len(pools) != 1 || len(pools[0]) != 7 || count < 7 {
			return Deny("revealed pet luck pool configuration changed")
		}
		chosen = append(chosen, pools[0]...)
	} else {
		for i := int64(0); i < count; i++ {
			roll, err := randomBelow(total)
			if err != nil {
				return err
			}
			for j, weight := range weights {
				roll -= gameconfig.Number(weight)
				if roll < 0 {
					index, err := randomBelow(int64(len(pools[j])))
					if err != nil {
						return err
					}
					chosen = append(chosen, pools[j][index])
					break
				}
			}
		}
	}
	for i := int64(0); i < count; i++ {
		id := int64(0)
		if i < int64(len(chosen)) {
			id = chosen[i]
		}
		r.Set(Key(16071, i), id)
	}
	return nil
}

func (e *Engine) ClaimPetLuck(r *storage.Role, ids []int64) (*Award, error) {
	count, cost := e.Config.Constants.N("PET_LUCK_COUNT"), e.Config.Constants.N("PET_LUCK_NEED_NUM")
	batch := e.Config.Constants.N("PET_BATCH_CATCH")
	if Get(r, Key(2004, 970)) == 0 || cost <= 0 || count < 1 || count > 100 || len(ids) == 0 ||
		(len(ids) != 1 && (int64(len(ids)) != batch || !e.petLuckVisible(r))) ||
		int64(len(ids)) > 100 || cost > 9007199254740991/int64(len(ids)) {
		return nil, Deny("invalid pet luck count")
	}
	needed := int64(len(ids)) * cost
	if Get(r, 31071) < needed {
		return nil, Deny("insufficient pet luck")
	}
	limit := count
	if e.petLuckVisible(r) {
		limit = 7
	}
	allowed := false
	for i := int64(0); i < limit; i++ {
		allowed = allowed || Get(r, Key(16071, i)) == ids[0]
	}
	pet := e.Config.Get("Pet", ids[0])
	if !allowed || pet == nil || pet.B("holy") || pet.B("pool_ban") {
		return nil, Deny("pet not in saved luck list")
	}
	for _, id := range ids {
		if id != ids[0] {
			return nil, Deny("pet luck batch must select one pet")
		}
	}
	a := NewAward()
	if err := e.Grant(r, a, ids[0], int64(len(ids))); err != nil {
		return nil, err
	}
	r.Set(31071, Get(r, 31071)-needed)
	for i := int64(0); i < count; i++ {
		r.Set(Key(16071, i), 0)
	}
	return a, nil
}
