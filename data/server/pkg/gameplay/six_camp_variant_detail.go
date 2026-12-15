package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

func (e *Engine) SixCampVariantDetail(r *storage.Role, id int64) (any, error) {
	p, ok := SixCampVariant(id)
	if !ok {
		return nil, Deny("variant activity missing")
	}
	if Get(r, Key(2004, p.Module)) == 0 {
		return nil, Deny("six camp peak locked")
	}

	start, _, _ := e.activityPeriod()
	periods := []any{}
	for i, h := range []int64{0, 1, 2, 24, 144} {
		next := []int64{1, 2, 24, 144, 168}[i]
		periods = append(periods, map[string]any{"id": i + 1, "beginTime": (start + h*3600) * 1000, "durationTime": next - h, "param": 1000000})
	}
	params := specialParameters("SixCampVariant")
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
	params["SIX_CAMP_PERIOD_TIME"] = "2=1|2;6=3|4;12=5|6;18=7|8"
	params["SIX_CAMP_BACK_SCORE_RATE"] = "10"
	params["SIX_CAMP_BACK_SCORE_LIMIT_RATE"] = "100"
	params["RED_CLIFFS_BORROWARRS_TIME"] = "14400"
	params["RED_CLIFFS_SACRIFICE_TIME"] = "14400"
	params["RED_CLIFFS_GAINARROWS_SEC"] = "60"
	params["RED_CLIFFS_BORROWARRS_REWARD"] = specialFixedRewardString("SixBorrow")
	params["RED_CLIFFS_WIND_BUFF"] = ""
	params["RED_CLIFFS_PURSUIT_CC_EFFECT"] = ""
	params["RED_CLIFFS_BORROWARRS_MAX_VALUE"] = "100000"
	params["RED_CLIFFS_BORROWARRS_MIN_RANK_VALUE"] = "1"
	params["FIGHT_DONG_FLY_GENERAL"] = fmt.Sprintf("1;%s|2;%s", specialFixedRewardString("SixFly"), specialFixedRewardString("SixFly"))
	params["FIGHT_DONG_FLY_GENERAL_TILE"] = "1=207;2=208"
	params["FIGHT_DONG_FLY_GENERAL_MOVE_SEC"] = "3600"
	params["FIGHT_DONG_FLY_GENERAL_SEC"] = "21600"
	params["SIX_CAMP_FIGHT_BUFF"] = "0"
	params["SIX_CAMP_MILITARY_EXPLOIT_BUFF"] = "0"
	if p.Map == 3 {
		params["SIX_CAMP_PERIOD_TIME"] = "2=1|2;6=3|4;10=5|6;14=7;18=8"
	}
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
	unique["sixCampMoraleConfigs"] = sixCampCatalogRows(sixCampCatalog.Morale)
	unique["sixCampPositionConfigs"] = sixCampCatalogRows(sixCampCatalog.Positions)
	// The native schedule renders all three floors even for a single-floor
	// local instance. These variants have no promotion points or floor awards.
	promote := []any{}
	for _, floor := range []int64{10000, 10001, 10002} {
		reward := ""
		if floor == 10000 {
			reward = sixCampCatalogRewards(sixCampCatalog.VariantEntryRewards)
		}
		promote = append(promote, map[string]any{"rankId": floor, "up": int64(0), "score": "1;0|2;0|3;0|4;0|5;0|6;0", "reward": reward})
	}
	unique["sixCampPromoteConfigs"] = promote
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
		if row.N("mapType") == p.Map {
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
	conditions, conditionData, conditionErr := e.SixCampVariantAchievementConditions(r, id)
	if conditionErr != nil {
		return nil, conditionErr
	}
	mall, counts, shopErr := e.sixCampCatalogShopDetail(r, id)
	if shopErr != nil {
		return nil, shopErr
	}
	return stampedActivityDetail(map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": fmt.Sprintf("six-camp-variant-v1-%s-%d", specialCatalogVersion+"-"+sixCampCatalogVersion(), start), "commonConfig": map[string]any{"mainConfig": e.SixCampVariantMain(id), "conditionConfig": conditions, "mallConfig": mall, "paramConfig": paramList, "lotteryConfig": []any{}, "rankConfig": sixCampVariantRankConfigs(id)}, "uniqueConfig": string(raw)}, "conditionDataList": conditionData, "mallBuyCountList": counts, "playerData": "{}"}, nil)
}
