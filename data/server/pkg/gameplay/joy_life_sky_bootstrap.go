package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Main is published only to naturally unlocked roles during the local activity window.
func (e *Engine) JoyLifeSkyMain(actor *storage.Role) any {
	start, end, show := e.activityPeriod()
	return map[string]any{"activityId": JoyLifeCivilizationAgainActivityID, "type": 274, "childType": 1, "serverId": Get(actor, 1061), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": end * 1000, "endShowTime": show * 1000, "settleEndTime": end * 1000, "name": "九霄补天记", "sort": 11, "round": 1}
}

func (e *Engine) JoyLifeSkyDetail(actor *storage.Role) (any, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life locked")
	}
	values := explorationParameters("JoySky")
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		values["XIUXIAN_PVP_IS_OPEN"] = "0"
	}
	keys := []string{}
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	params := []any{}
	for _, key := range keys {
		params = append(params, map[string]any{"param": key, "value": values[key]})
	}
	unique, err := json.Marshal(map[string]any{"joyLifePeriodConfigs": []any{map[string]any{"id": 1, "durationTime": 0}, map[string]any{"id": 2, "durationTime": 144}, map[string]any{"id": 3, "durationTime": 24}}})
	if err != nil {
		return nil, err
	}
	mall, counts, err := e.joySkyShopDetail(actor)
	if err != nil {
		return nil, err
	}
	conditions, data, err := e.JoyLifeSkyAchievementConditions(actor)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	return e.DecorateExpandedActivityTasks(nil, actor, 817, map[string]any{"activityId": JoyLifeCivilizationAgainActivityID, "detailConfig": map[string]any{"md5": fmt.Sprintf("joy-sky-%s-%d-%s", specialCatalogVersion+explorationCatalogVersion, start, values["XIUXIAN_PVP_IS_OPEN"]), "commonConfig": map[string]any{"mainConfig": e.JoyLifeSkyMain(actor), "conditionConfig": conditions, "mallConfig": mall, "paramConfig": params, "lotteryConfig": joySkyTreasureConfig(), "rankConfig": joySkyRankConfigs()}, "uniqueConfig": string(unique)}, "conditionDataList": data, "mallBuyCountList": counts, "playerData": "{}"})
}
