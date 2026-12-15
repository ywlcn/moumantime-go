package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) YanFireMain() any {
	start, _, show := e.activityPeriod()
	return map[string]any{"activityId": YanFireActivityID, "type": 229, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": (start + 34*3600) * 1000, "endTime": (start + 106*3600) * 1000, "settleEndTime": (start + 107*3600) * 1000, "endShowTime": show * 1000, "name": "烽火燕云", "sort": 10, "round": 1}
}

// Explicit local event parameters, preserving the original parser contract.
// This does not publish the event; the parent must close the remaining battle
// protocols before adding YanFireMain to the login activity list.
func (e *Engine) YanFireDetail(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire locked")
	}
	values := specialParameters("YanFire")
	values["JUNGLE_REWARD_LIST"] = fmt.Sprintf("%s|%s|%s|%s", specialFixedRewardString("YanJungle"), specialFixedRewardString("YanJungle"), specialFixedRewardString("YanJungle"), specialFixedRewardString("YanJungle"))
	keys := []string{}
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	params := []any{}
	for _, k := range keys {
		params = append(params, map[string]any{"param": k, "value": values[k]})
	}
	morale := []any{map[string]any{"id": 1, "needMini": 80, "needPowerRate": 0, "name": "高昂", "color": "#A8EC7C"}, map[string]any{"id": 2, "needMini": 40, "needPowerRate": 50, "name": "稳定", "color": "#FFFFFF"}, map[string]any{"id": 3, "needMini": 0, "needPowerRate": 100, "name": "低落", "color": "#E25E4E"}}
	jobs := []any{}
	for i := 1; i <= 9; i++ {
		jobs = append(jobs, map[string]any{"positionId": i, "name": fmt.Sprintf("官职%d", i), "nameImg": "", "reward": specialFixedRewardString("YanJob"), "beWorshipReward": specialFixedRewardString("YanJobWorship")})
	}
	unique, err := json.Marshal(map[string]any{"yanFireMoraleConfig": morale, "yanFireJobConfig": jobs})
	if err != nil {
		return nil, err
	}
	generic, err := e.GenericActivityDetail(r, 813)
	if err != nil {
		return nil, err
	}
	fund := generic.(map[string]any)
	common := fund["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range common["mallConfig"].([]any) {
		mall := raw.(map[string]any)
		id := mall["mallTempMsg"].(map[string]any)["id"].(int64)
		if id == 1 || id == 2 {
			mall["fundParam"] = fmt.Sprintf("%d|7|%d|100", id, id)
		}
	}
	start, _, _ := e.activityPeriod()
	out := map[string]any{"activityId": YanFireActivityID, "detailConfig": map[string]any{"md5": fmt.Sprintf("yan-fire-bootstrap-v2-%s-%d", specialCatalogVersion, start), "commonConfig": map[string]any{"mainConfig": e.YanFireMain(), "conditionConfig": common["conditionConfig"], "mallConfig": common["mallConfig"], "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": YanFireRankConfig()}, "uniqueConfig": string(unique)}, "conditionDataList": fund["conditionDataList"], "mallBuyCountList": fund["mallBuyCountList"], "playerData": fund["playerData"]}
	if err := stampActivityConfig(out); err != nil {
		return nil, err
	}
	return out, nil
}
