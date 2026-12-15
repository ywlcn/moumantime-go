package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func (e *Engine) PetFightMain() any {
	return e.genericMain(ActivityDefinition{ID: PetFightActivityID, Type: 128, Child: 1, Name: "异兽切磋"})
}
func (e *Engine) PetFightDetail(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 975)) == 0 {
		return nil, Deny("pet fight locked")
	}
	params := []any{}
	for k, v := range specialParameters("PetFight") {
		params = append(params, map[string]any{"param": k, "value": v})
	}
	quality := specialActivities.PetQuality
	unique, err := json.Marshal(map[string]any{"quality": quality})
	if err != nil {
		return nil, err
	}
	rank := []any{map[string]any{"activityId": PetFightActivityID, "id": 1, "type": 411, "title": "切磋积分", "desc": "积分排行", "rewards": "", "masterRewards": "", "params": "1|100|0|0"}}
	out := map[string]any{"activityId": PetFightActivityID, "detailConfig": map[string]any{"md5": "pet-fight-" + specialCatalogVersion, "commonConfig": map[string]any{"mainConfig": e.PetFightMain(), "conditionConfig": []any{}, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": rank}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"}
	if err := e.AppendCompletionShopDetail(r, 809, out); err != nil {
		return nil, err
	}
	return e.DecorateExpandedActivityTasks(nil, r, 809, out)
}

// Scores use committed role projections. Other participants are refreshed on
// their next room poll; this local event has no rank prize entitlement.
func (e *Engine) PetFightRank(r *storage.Role, roles []*storage.Role, id, tid int64, status bool) (any, error) {
	if id != PetFightActivityID || tid != 411 || Get(r, Key(2004, 975)) == 0 {
		return nil, Deny("pet fight ranking unavailable")
	}
	roles = append([]*storage.Role(nil), roles...)
	start, _, _ := e.activityPeriod()
	sort.Slice(roles, func(i, j int) bool {
		a, b := Get(roles[i], 3115), Get(roles[j], 3115)
		if a == b {
			return roles[i].ID < roles[j].ID
		}
		return a > b
	})
	list := []any{}
	mine := int64(0)
	for _, other := range roles {
		if Get(other, 1061) != Get(r, 1061) || Get(other, 3115) <= 0 || Get(other, Key(2004, 975)) == 0 || other.State["petFight:period"] != start {
			continue
		}
		rank := int64(len(list)) + 1
		if other.ID == r.ID {
			mine = rank
		}
		list = append(list, map[string]any{"id": other.ID, "rank": rank, "score": Get(other, 3115), "param": "0000"})
		if len(list) >= 100 {
			break
		}
	}
	if status {
		return map[string]any{"myRank": mine, "reward": true}, nil
	}
	return map[string]any{"list": list, "myRank": mine, "myValue": Get(r, 3115)}, nil
}

// Remove obsolete client room flags when a bounded history or period changes.
func clearPetFightHistory(r *storage.Role, history []int64) {
	keep := map[int64]bool{}
	for _, id := range history {
		keep[id] = true
	}
	for raw := range r.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id%100000 == 7115 && !keep[id/100000] {
			r.Set(id, false)
		}
	}
}

func (e *Engine) PetFightDaily(r *storage.Role) {
	if Get(r, Key(2004, 975)) == 0 {
		return
	}
	if r.State == nil {
		r.State = map[string]int64{}
	}
	day := (e.Sec() + 28800) / 86400
	if r.State["petFight:day"] != day {
		for _, pet := range e.Config.Tables["Pet"] {
			r.Set(Key(2115, pet.N("tid")), 0)
		}
		r.State["petFight:day"] = day
	}
	start, _, _ := e.activityPeriod()
	if r.State["petFight:period"] != start {
		r.State["petFight:period"] = start
		r.Set(1115, 0)
		r.Set(3115, 0)
		r.Set(4115, 0)
		r.Set(5115, 0)
		r.Set(6115, 0)
		clearPetFightHistory(r, nil)
	}
}
