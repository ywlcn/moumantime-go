package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

func (e *Engine) SixCampPeakMain() any {
	start, _, show := e.activityPeriod()
	return map[string]any{"activityId": SixCampPeakActivityID, "type": 227, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": (start + 144*3600) * 1000, "endShowTime": show * 1000, "settleEndTime": (start + 144*3600 + 60) * 1000, "name": "巅峰三国", "sort": 21, "round": 1, "matchRank": 1}
}
func (e *Engine) SixCampPeakDetail(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp peak locked")
	}
	id := SixCampPeakActivityID
	start, _, _ := e.activityPeriod()
	periods := []any{}
	for i, h := range []int64{0, 24, 26, 144} {
		next := []int64{24, 26, 144, 168}[i]
		periods = append(periods, map[string]any{"id": i + 1, "beginTime": (start + h*3600) * 1000, "durationTime": next - h, "param": 12})
	}
	params := specialParameters("SixCampPeak")
	sixCampInactiveBuffParameters(params)
	params["SIX_CAMP_TROOPS_UPPER_LIMIT"] = "0=1|2|1|0|1"
	params["SIX_CAMP_QUICK_CLICK"] = "10"
	// Native tip: 100 earned ranked merit unlocks one dispatch; one reserve
	// grants 10 non-ranked merit. Hunting starts at third venue preparation.
	params["SIX_CAMP_BACK_SCORE_RATE"] = "10"
	params["SIX_CAMP_BACK_SCORE_LIMIT_RATE"] = "100"
	params["SIX_CAMP_BACK_SCORE_TIME"] = "3|0"
	params["SIX_CAMP_GUESS_END_TIME"] = "2"
	params["SIX_CAMP_KING_TIME"] = "120"
	params["SIX_CAMP_RESULT_TIME"] = "60"
	params["SIX_CAMP_AREA_BUFF"] = "0"
	params["SIX_CAMP_PERIOD_TIME"] = "0=1|2;2=3|4;4=5|6;6=7|8"
	paramList := []any{}
	params["SIX_CAMP_WORSHIP_REWARD"] = specialFixedRewardString("Worship")
	keys := []string{}
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		paramList = append(paramList, map[string]any{"param": k, "value": params[k]})
	}
	unique := map[string]any{"sixCampPeriodConfigs": periods, "sixCampMoraleConfigs": []any{map[string]any{"id": 1, "name": "平稳", "min": 0, "max": 100, "powerRate": 1000}}, "sixCampPositionConfigs": []any{map[string]any{"id": 1, "name": "盟主", "content": "统领联盟", "beWorshipReward": specialFixedRewardString("Worship")}, map[string]any{"id": 2, "name": "成员", "content": "联盟成员", "beWorshipReward": specialFixedRewardString("Worship")}}, "sixCampBuffConfigs": []any{}, "sixCampNpcConfigs": []any{}, "sixCampPromoteConfigs": []any{}, "sixCampConscriptionConfigs": []any{}, "sixCampSoldierAddUpConfigs": []any{}}
	unique["sixCampBuffConfigs"] = sixCampBuffConfigs()
	unique["sixCampPromoteConfigs"] = sixCampPeakScheduleConfigs()
	unique["sixCampMoraleConfigs"] = sixCampCatalogRows(sixCampCatalog.Morale)
	unique["sixCampPositionConfigs"] = sixCampCatalogRows(sixCampCatalog.Positions)
	ageConfigs := []any{}
	for _, row := range e.Config.Tables["LeaderAge"] {
		ageConfigs = append(ageConfigs, map[string]any{"id": row.N("tid"), "efficiency": 1})
	}
	unique["sixCampConscriptionConfigs"] = ageConfigs
	soldiers := []any{}
	for _, row := range e.Config.Tables["Soldier"] {
		soldiers = append(soldiers, map[string]any{"id": row.N("tid"), "addUp": 0})
	}
	unique["sixCampSoldierAddUpConfigs"] = soldiers
	npcTypes := map[int64]bool{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 2 {
			npcTypes[row.N("npc_type")] = true
		}
	}
	npcs := []any{}
	for kind := range npcTypes {
		npcs = append(npcs, map[string]any{"id": int64(10000), "type": kind, "force": sixCampLocalTerritoryForce, "wallHpRate": int64(1000), "durableWall": int64(100), "defenderId": strings.TrimSuffix(strings.Repeat("1|2|", 50), "|"), "defenderRate": strings.TrimSuffix(strings.Repeat("1000|", 100), "|")})
	}
	sort.Slice(npcs, func(i, j int) bool {
		return gameconfig.Row(npcs[i].(map[string]any)).N("type") < gameconfig.Row(npcs[j].(map[string]any)).N("type")
	})
	unique["sixCampNpcConfigs"] = npcs
	raw, err := json.Marshal(unique)
	if err != nil {
		return nil, err
	}
	conditions, conditionData, err := e.SixCampPeakAchievementConditions(r)
	if err != nil {
		return nil, err
	}
	conditions = append(conditions, sixCampPeakGuessConditions()...)
	mall, counts, shopErr := e.sixCampCatalogShopDetail(r, id)
	if shopErr != nil {
		return nil, shopErr
	}
	return stampedActivityDetail(map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": fmt.Sprintf("six-camp-peak-config-v5-hunt-%s-%d", specialCatalogVersion+"-"+sixCampCatalogVersion(), start), "commonConfig": map[string]any{"mainConfig": e.SixCampPeakMain(), "conditionConfig": conditions, "mallConfig": mall, "paramConfig": paramList, "lotteryConfig": []any{}, "rankConfig": sixCampPeakAllRankConfigs()}, "uniqueConfig": string(raw)}, "conditionDataList": conditionData, "mallBuyCountList": counts, "playerData": "{}"}, nil)
}
