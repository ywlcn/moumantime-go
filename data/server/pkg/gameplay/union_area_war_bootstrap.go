package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Detail is queryable for protocol consumers; it does not publish the full Main.
func (e *Engine) UnionAreaWarDetail(actor *storage.Role) (any, error) {
	if Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory detail locked")
	}
	p, end, show := e.activityPeriod()
	main := map[string]any{"activityId": 820, "type": 129, "childType": 1, "serverId": Get(actor, 1061), "beginShowTime": p * 1000, "beginTime": p * 1000, "endTime": end * 1000, "endShowTime": show * 1000, "settleEndTime": end * 1000, "name": "领地战", "sort": 15, "round": 1}
	times := []any{map[string]any{"id": 0, "beginTime": p * 1000}}
	for round := int64(1); round <= 3; round++ {
		start := p + 86400 + (round-1)*40*3600
		for phase, offset := range []int64{0, 24 * 3600, 25 * 3600} {
			times = append(times, map[string]any{"id": (round-1)*3 + int64(phase) + 1, "beginTime": (start + offset) * 1000})
		}
	}
	times = append(times, map[string]any{"id": 10, "beginTime": end * 1000})
	levels := []any{}
	for lv := int64(1); lv <= 5; lv++ {
		levels = append(levels, map[string]any{"id": lv, "moraleLevel": 0, "hpAdd": (lv - 1) * 100, "needProcess": 100})
	}
	values := map[string]string{"UNION_AREA_WAR_BLOOD_PARAM": "1000", "UNION_AREA_WAR_DONATE_ADD_PARAM": "1-112;0", "UNION_AREA_WAR_ELIMINATE_PARTONS_BUY_ITEM_NUM": fmt.Sprintf("0,9007199254740991|%d", territoryAttackCost), "UNION_AREA_WAR_REWARD_SHOVEL_NUM": "", "UNION_AREA_WAR_DESERT_FLOOR_PARAM": "", "UNION_AREA_WAR_MAMMON_HELP_CONSUME": "101000=0", "UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE": "", "UNION_AREA_WAR_ELIMINATE_PARTONS_BUY_ITEM_ID": "101000", "UNION_AREA_WAR_ELIMINATE_KILL_REWARD": fmt.Sprintf("101000=%d,1", territoryLeaderReward), "UNION_AREA_WAR_ELIMINATE_GIANT_KILL_REWARD": fmt.Sprintf("101000=%d,1", territoryGiantReward), "UNION_AREA_WAR_DESERT_SHOVEL_ITEM_ID": "101000", "UNION_AREA_WAR_ELIMINATE_FREE_LIMIT": fmt.Sprint(territoryEnergyLimit), "UNION_AREA_WAR_ELIMINATE_FREE_TIME": fmt.Sprint(territoryEnergySeconds), "UNION_AREA_WAR_ELIMINATE_ITEM_ID": "101000", "UNION_AREA_WAR_DRAGON_REWARD": "", "UNION_AREA_WAR_PEACE_CD": "0", "UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE_HEZONG": "", "UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE_LIANHENG": "", "UNION_AREA_WAR_MAMMON_HELP_EFFECT_LIMIT": "0", "UNION_AREA_WAR_NPC_BLOOD_PARAM": "", "UNION_AREA_WAR_NPC_GIANT_PARAM": "", "UNION_AREA_DESERT_FLOOR_OUT_WEIGH": "0", "CONSUME_TIME": "1", "UNION_AREA_WAR_DESERT_MERGE_PARAM": "", "UNION_AREA_JUMP_UNLOCK_COUNT": "0", "UNION_AREA_MULTIPLE_UNLOCK_COUNT": "0", "UNION_AREA_RESULT_TIME": "0", "REWARD_PREVIEW_TYPE": "0", "UNION_AREA_WAR_AUTO_MAMMON_UNLOCK": "0"}
	territoryTreasureParams(values)
	territoryDragonParams(values)
	keys := []string{}
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	params := []any{}
	for _, k := range keys {
		params = append(params, map[string]any{"param": k, "value": values[k]})
	}
	floors, choices := territoryTreasureConfig()
	unique, err := json.Marshal(map[string]any{"donateConfigs": UnionAreaWarDonateConfigs(), "peakHoldTimeConfigs": times, "peakHoldBaseConfigs": levels, "groupConfig": []any{}, "desertFloorConfigs": floors, "desertOptionalConfig": choices})
	if err != nil {
		return nil, err
	}
	return map[string]any{"activityId": 820, "detailConfig": map[string]any{"md5": fmt.Sprintf("territory-dragon-v1-%d", p), "commonConfig": map[string]any{"mainConfig": main, "conditionConfig": territoryGuessConditions(), "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"}, nil
}
