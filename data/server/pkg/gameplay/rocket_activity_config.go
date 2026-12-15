package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

// These three cfg556 Item.show_name values are indices in the supplied tb
// language resource. Dynamic spacesuitName uses i18n.get, not tb.__get, so it
// must receive the resolved text. Preserve already localized configuration.
func rocketSpacesuitDisplayName(raw any) string {
	switch name := fmt.Sprint(raw); name {
	case "22543":
		return "普通宇航服"
	case "22545":
		return "高级宇航服"
	case "22547":
		return "特级宇航服"
	default:
		return name
	}
}

func rocketDefinition() ActivityDefinition {
	return activityDefinitionByID(RocketActivityID)
}

// All dynamic tables below are local rules. The table names, field types,
// parse delimiters and static item/appearance identities come from cfg556.
func (e *Engine) decorateRocket(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	if mall, ok := cc["mallConfig"].([]any); ok {
		for _, raw := range mall {
			row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
			kind := int64(353)
			if row["id"] == int64(3) {
				kind = 352
			}
			if row["id"] == int64(4) {
				kind = 354
			}
			row["shopType"] = kind
		}
	}
	ranks := []any{}
	for rank := int64(2810); rank <= 2812; rank++ {
		for i, raw := range genericRankConfig(RocketActivityID, rank) {
			row := raw.(map[string]any)
			row["id"] = (rank-2809)*100 + int64(i)
			row["title"] = []string{"制作排行", "开拓排行", "最强星球"}[rank-2810]
			ranks = append(ranks, row)
		}
	}
	cc["rankConfig"] = ranks
	params := []any{}
	for _, v := range [][2]string{{"KUAFU_ATTEND_CRITERIA", "4"}, {"KUAFU_ROCKET_MAKE_CONSUME", "181002=1"}, {"KUAFU_ROCKET_VENUE_LIMIT", "3"}, {"KUAFU_ROCKET_LAUNCH_TIME", "3600"}, {"KUAFU_ROCKET_PRIORITY_BOARD_TIME", "600"}, {"KUAFU_ROCKET_FULL_PREPARE_TIME", "300"}, {"KUAFU_ROCKET_LIFT_OFF_TIME", "60"}, {"KUAFU_ROCKET_URGENT_TIME", "3600"}, {"KUAFU_ROCKET_URGENT_PREPARE_TIME", "60"}, {"KUAFU_MESSAGE_WORD_LIMIT", "80"}, {"KUAFU_STAGE2_NUMBER", "30"}, {"KUAFU_PROSPERITY_TRANSFORM_RATIO", "100"}, {"KUAFU_MAP_EMPIRE_COUNT", "100"}, {"COMMON_PUBLICITY_PERIOD", "0"}, {"KUAFU_ROCKET_MAKE_PSEUDO_RANDOM", "0|0"}, {"KUAFU_EMPIRE_PROSPERITY", "100"}, {"KUAFU_ROCKET_HONOR_ITEM", "181001"}, {"KUAFU_PROSPERITY_TRANSFORM_ITEM", "182004"}, {"KUAFU_STAGE2_GROUP", "1"}, {"KUAFU_MAKE_RANK_GROUP", "1"}} {
		params = append(params, map[string]any{"param": v[0], "value": v[1]})
	}
	makeRows, rocketRows, suitRows, ships, planets, pioneers := []any{}, []any{}, []any{}, []any{}, []any{}, []any{}
	makeHonor, rocketHonor, suitHonor := "", "", ""
	for i := int64(1); i <= 12; i++ {
		item := 181002 + i
		suit := 181015 + (i-1)/4
		ship := 182001 + (i-1)/4
		row := e.Config.Get("RocketMake", i)
		quality := e.Config.Get("Item", item).N("quality")
		makeRows = append(makeRows, map[string]any{"id": i, "makeType": 1, "makeName": fmt.Sprint(row["name"]), "desc": fmt.Sprint(row["desc"]), "makeQuality": quality, "makeAward": fmt.Sprintf("%d=1|%d=1", item, suit)})
		rocketRows = append(rocketRows, map[string]any{"id": i, "itemId": item, "berthCount": row.N("carryingCapacity"), "launchAward": "181001=5", "liftOffAward": fmt.Sprintf("%d=1", ship), "recoveryRate": 10000, "recoveryAward": "181002=1"})
		if i > 1 {
			makeHonor += "|"
			rocketHonor += "|"
		}
		makeHonor += fmt.Sprintf("%d,1", i)
		rocketHonor += fmt.Sprintf("%d,5,0", item)
	}
	for i := int64(1); i <= 3; i++ {
		item := 181014 + i
		suitRows = append(suitRows, map[string]any{"id": i, "spacesuitName": rocketSpacesuitDisplayName(e.Config.Get("Item", item)["show_name"]), "itemId": item, "berthAward": "181001=2", "liftOffAward": fmt.Sprintf("%d=1", 182000+i)})
		if i > 1 {
			suitHonor += "|"
		}
		suitHonor += fmt.Sprintf("%d,2,0", item)
		ships = append(ships, map[string]any{"id": i, "spaceshipName": fmt.Sprint(e.Config.Get("Item", 182000+i)["show_name"]), "spaceshipQuality": i + 3, "itemId": 182000 + i, "planetWeight": fmt.Sprintf("%d=100", i+3), "spaceshipConsume": fmt.Sprintf("%d=1", 182000+i), "purchaseLimit": 100, "transformAward": fmt.Sprintf("182004=%d", i)})
		planets = append(planets, map[string]any{"id": i, "planetQuality": i + 3, "quality": i + 3, "spec": i, "prosperity": i * 100, "entryCountWeight": "0=100", "entryQualityWeight": "1=100", "entrySafety": "0=0", "settleAward": fmt.Sprintf("100000=%d", i*100), "settleTimes": 1800})
	}
	for _, p := range [][2]string{{"KUAFU_MAKE_HONOR", makeHonor}, {"KUAFU_ROCKET_HONOR", rocketHonor}, {"KUAFU_SPACESUIT_HONOR", suitHonor}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	for i, n := range []int64{1, 5, 10, 20, 50, 100} {
		pioneers = append(pioneers, map[string]any{"id": i + 1, "pioneerCount": n, "award": "101000=1", "desc": "参观开拓成果", "jump": 0})
	}
	times := []any{}
	for _, v := range [][5]int64{{1, 1, 2, 1, 4320}, {2, 1, 4, 4, 5760}, {3, 2, 2, 4, 4320}, {4, 2, 4, 7, 1440}} {
		times = append(times, map[string]any{"timeId": v[0], "stage": v[1], "stageType": v[2], "beginDay": v[3], "beginTime": 0, "durTime": v[4]})
	}
	raw, _ := json.Marshal(map[string]any{"t_s_activity_kuafu_time": times, "t_s_activity_kuafu_make": makeRows, "t_s_activity_kuafu_rocket": rocketRows, "t_s_activity_kuafu_spacesuit": suitRows, "t_s_activity_kuafu_spaceship": ships, "t_s_activity_kuafu_planet": planets, "t_s_activity_kuafu_awardpool": []any{}, "t_s_activity_kuafu_entry": []any{}, "t_s_activity_kuafu_pioneeraward": pioneers})
	dc["uniqueConfig"] = string(raw)
	cc["paramConfig"] = params
}

func (e *Engine) RocketExploreProject(r *storage.Role, count int64) error {
	p, err := e.activityProgress(r, RocketActivityID)
	if err != nil {
		return err
	}
	p.Progress[2] = count
	return saveActivityProgress(r, RocketActivityID, p)
}
