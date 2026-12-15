package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WarFightLoot struct {
	ID     int64   `json:"recordId" msgpack:"recordId"`
	Items  []int64 `json:"itemList" msgpack:"itemList"`
	Counts []int64 `json:"countList" msgpack:"countList"`
	Gain   bool    `json:"gain" msgpack:"gain"`
	Enemy  int64   `json:"enemyId" msgpack:"enemyId"`
	City   int64   `json:"cityTid" msgpack:"cityTid"`
	Killed int64   `json:"dieCount" msgpack:"dieCount"`
}
type WarFightLootState struct {
	Next    int64
	Seen    map[string]bool
	Records []WarFightLoot
}

// Local rule where the original server drop formula is unavailable: season
// NPC kills award one 110365 per complete thousand enemy soldiers, claimable once.
func (e *Engine) warProduceFightLoot(r *storage.Role, key string, npc, city, killed int64) error {
	if Get(r, 62041) == 0 || killed < 1000 {
		return nil
	}
	all, err := readPrivate[WarFightLootState](r, "war:fight-loot")
	if err != nil {
		return err
	}
	if all.Seen == nil {
		all.Seen = map[string]bool{}
	}
	if all.Seen[key] {
		return nil
	}
	if e.Config.Get("Item", 110365) == nil {
		return Deny("season loot item missing")
	}
	all.Next++
	all.Seen[key] = true
	all.Records = append(all.Records, WarFightLoot{ID: all.Next, Items: []int64{110365}, Counts: []int64{killed / 1000}, Enemy: npc, City: city, Killed: killed})
	r.Set(61041, true)
	return writePrivate(r, "war:fight-loot", all)
}
func WarFightLootRecords(r *storage.Role) ([]WarFightLoot, error) {
	all, err := readPrivate[WarFightLootState](r, "war:fight-loot")
	if err != nil {
		return nil, err
	}
	if all.Records == nil {
		return []WarFightLoot{}, nil
	}
	return all.Records, nil
}
func (e *Engine) WarGetFightAward(shared, r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	all, err := readPrivate[WarFightLootState](r, "war:fight-loot")
	if err != nil {
		return nil, err
	}
	award := NewAward()
	received := 0
	for i := range all.Records {
		v := &all.Records[i]
		if v.Gain {
			continue
		}
		if len(v.Items) != len(v.Counts) || len(v.Items) == 0 {
			return nil, Deny("invalid durable fight loot")
		}
		for j, id := range v.Items {
			if v.Counts[j] <= 0 {
				return nil, Deny("invalid fight loot amount")
			}
			if err = e.Grant(r, award, id, v.Counts[j]); err != nil {
				return nil, err
			}
		}
		v.Gain = true
		received++
	}
	if received == 0 {
		return nil, Deny("no unclaimed fight loot")
	}
	sort.Slice(all.Records, func(i, j int) bool { return all.Records[i].ID < all.Records[j].ID })
	cap := int(e.Config.Constants.N("WAR_MY_RECORD"))
	if cap <= 0 {
		return nil, Deny("war record cap missing")
	}
	if len(all.Records) > cap {
		all.Records = all.Records[len(all.Records)-cap:]
	}
	r.Set(61041, false)
	if err = writePrivate(r, "war:fight-loot", all); err != nil {
		return nil, err
	}
	return award, nil
}
