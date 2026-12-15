package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

func (e *Engine) ChaosJourneyMain(actor *storage.Role) any {
	p, end, show := e.activityPeriod()
	return map[string]any{"activityId": 818, "type": 270, "childType": 1, "serverId": Get(actor, 1061), "beginShowTime": p * 1000, "beginTime": (p + 86400) * 1000, "endTime": end * 1000, "settleEndTime": end * 1000, "endShowTime": show * 1000, "name": "混沌之旅", "sort": 13, "round": 1}
}
func (e *Engine) ChaosJourneyDetail(actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos journey locked")
	}
	p, _, _ := e.activityPeriod()
	values := explorationParameters("Chaos")
	buildCosts := []string{}
	for _, rule := range explorationCatalog.CityBuild {
		buildCosts = append(buildCosts, fmt.Sprintf("%d=%d,%d", rule.Item, rule.Cost, rule.Experience))
	}
	values["CHAOS_JOURNEY_CITY_BUILD_COST"] = strings.Join(buildCosts, "|")
	keys := []string{}
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	params := []any{}
	for _, k := range keys {
		params = append(params, map[string]any{"param": k, "value": values[k]})
	}
	cities, regions, events, groups := explorationRows(explorationCatalog.Cities), explorationRows(explorationCatalog.Regions), explorationRows(explorationCatalog.Events), explorationRows(explorationCatalog.Groups)
	for _, raw := range regions {
		row := raw.(gameconfig.Row)
		if native := e.Config.Get("ChaosJourneyArea", row.N("id")); native != nil {
			row["name"] = fmt.Sprint(native["show_name"])
		}
	}
	buffs := []string{}
	for _, row := range explorationCatalog.Buffs {
		buffs = append(buffs, fmt.Sprintf("%d=1,1", row.N("itemId")))
	}
	for _, raw := range events {
		row := raw.(gameconfig.Row)
		if row.N("eventType") == 4 {
			prize := specialActivities.ChaosCaves[row.N("area")]
			row["reward"] = fmt.Sprintf("%d=%d,%d;%s", prize.Item, prize.Count, prize.Count, strings.Join(buffs, "|"))
		}
	}
	rewards := []any{}
	for index, prizes := range [][]ActivityPrize{specialActivities.ChaosCompose.Normal, specialActivities.ChaosCompose.Rare} {
		items, weights := []string{}, []string{}
		for _, prize := range prizes {
			items = append(items, fmt.Sprintf("%d=%d", prize.Item, prize.Count))
			weights = append(weights, "1")
		}
		quality, weight, protect := int64(4), specialActivities.ChaosCompose.Period-1, int64(0)
		if index == 1 {
			quality, weight, protect = 6, 1, specialActivities.ChaosCompose.Period
		}
		rewards = append(rewards, map[string]any{"id": index + 1, "quality": quality, "qualityWeight": weight, "reward": strings.Join(items, "|"), "rewardWeight": strings.Join(weights, "|"), "rewardCount": 1, "isBig": index, "protect": protect})
	}
	unique, err := json.Marshal(map[string]any{"t_s_activity_chaos_city": cities, "t_s_activity_chaos_region": regions, "t_s_activity_chaos_buff": explorationRows(explorationCatalog.Buffs), "t_s_activity_chaos_event": events, "t_s_activity_chaos_reward": rewards, "t_s_activity_chaos_group": groups})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"activityId": 818, "detailConfig": map[string]any{"md5": fmt.Sprintf("chaos-%s-%d", specialCatalogVersion+explorationCatalogVersion, p), "commonConfig": map[string]any{"mainConfig": e.ChaosJourneyMain(actor), "conditionConfig": []any{}, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": chaosRankRewardConfig()}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"}
	if err := e.AppendCompletionShopDetail(actor, 818, out); err != nil {
		return nil, err
	}
	decorated, err := e.DecorateExpandedActivityTasks(nil, actor, 818, out)
	if err != nil {
		return nil, err
	}
	return e.DecorateChaosFund(actor, decorated.(map[string]any))
}
