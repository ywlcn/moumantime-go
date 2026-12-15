package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type ItemUseEntry struct {
	ID, Count int64
	Index     *int64
}

// Called inside one role transaction so any invalid later entry rolls back all.
func (e *Engine) UseItems(r *storage.Role, entries []ItemUseEntry) (*Award, error) {
	if len(entries) == 0 || len(entries) > 100 {
		return nil, Deny("invalid batch item list")
	}
	result := NewAward()
	var total int64
	for _, entry := range entries {
		total += entry.Count
		if entry.Count < 1 || entry.Count > maxConsumableCount || total > maxConsumableCount {
			return nil, Deny("batch item limit")
		}
		item := e.Config.Get("Item", entry.ID)
		if item == nil {
			return nil, Deny("unknown batch item")
		}
		if item.N("effect") == 7 {
			params := item.A("effect_param")
			if entry.Index == nil || *entry.Index < 0 || len(params) != 1 {
				return nil, Deny("invalid selected reward")
			}
			pack := e.Config.Get("AwardPack", gameconfig.Number(params[0]))
			if pack == nil || *entry.Index >= int64(len(pack.A("list"))) {
				return nil, Deny("selected reward out of range")
			}
			if limit := item.N("batch_use_limit"); limit > 0 && entry.Count > limit {
				return nil, Deny("item batch limit")
			}
			if err := Spend(r, entry.ID, entry.Count); err != nil {
				return nil, err
			}
			if err := e.grantSelectedPackReward(r, result, gameconfig.Number(pack.A("list")[*entry.Index]), entry.Count); err != nil {
				return nil, err
			}
		} else {
			if entry.Index != nil || (item.N("effect") != 2 && item.N("effect") != 8) {
				return nil, Deny("item is not a batch resource box")
			}
			a, err := e.UseItem(r, entry.ID, entry.Count, nil, nil)
			if err != nil {
				return nil, err
			}
			result.IDs = append(result.IDs, a.IDs...)
			result.Counts = append(result.Counts, a.Counts...)
		}
	}
	return result, nil
}

// grantSelectedPackReward applies one AwardItem choice count times (box opens).
func (e *Engine) grantSelectedPackReward(r *storage.Role, a *Award, awardItemID, count int64) error {
	row := e.Config.Get("AwardItem", awardItemID)
	if row == nil || row.N("count") <= 0 || count < 1 || row.N("count") > 9007199254740991/count {
		return Deny("invalid selected reward amount")
	}
	if e.Config.Get("AwardPack", row.N("item")) != nil {
		if row.N("count")*count > maxRandomConsumableCount {
			return Deny("nested selection limit")
		}
		for n := int64(0); n < row.N("count")*count; n++ {
			if err := e.DrawPack(r, a, row.N("item"), 0); err != nil {
				return err
			}
		}
		return nil
	}
	return e.Grant(r, a, row.N("item"), row.N("count")*count)
}
