package gameplay

import (
	"encoding/json"
	"fmt"
	"strings"
)

func lionTreasureDefinition() ActivityDefinition {
	return activityDefinitionByID(844)
}
func decorateLionTreasure(d ActivityDefinition, detail map[string]any) {
	if d.ID != 844 {
		return
	}
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	rows := []any{}
	for i, v := range lionPrizes() {
		rows = append(rows, map[string]any{"activityId": int64(844), "id": int64(i + 1), "lv": int64(1), "weight": activityRewardPools["lion.common"][i].Weight, "reward": fmt.Sprintf("%d=%d", v[0], v[1])})
	}
	rows = append(rows, map[string]any{"activityId": int64(844), "id": int64(9), "lv": int64(2), "weight": int64(0), "reward": activityPrizeString(activityRewardPools["lion.rare"][0].Rewards, "|")})
	raw, _ := json.Marshal(map[string]any{"draws": rows})
	cfg["uniqueConfig"] = string(raw)
	params := []any{}
	for _, kv := range [][2]string{{"LIONTREASURE_DRAW_ITEM_ID", "101000"}, {"EXCHANGE_SCORE_ITEM_ID", "100000"}, {"LIONTREASURE_DRAW_TEN", "10"}, {"LIONTREASURE_DRAW_OPP_ADD", "1"}, {"LIONTREASURE_DRAW_SCORE_NUM", "1"}, {"LIONTREASURE_DRAW_OPP_MAX", "10"}, {"LIONTREASURE_DRAW_RARE_WEIGHT_PARAM", "0;0|10;1000"}, {"LIONTREASURE_DRAW_RARE_POOL", "112001=5;100|112002=5;100"}, {"LIONTREASURE_DRAW_RARE_POOL_LIMIT", "0|0"}, {"LIONTREASURE_DRAW_NOTICE", "1"}} {
		if kv[0] == "LIONTREASURE_DRAW_RARE_POOL" {
			parts := []string{}
			for _, row := range activityRewardPools["lion.rare"] {
				p := row.Rewards[0]
				parts = append(parts, fmt.Sprintf("%d=%d;100", p.Item, p.Count))
			}
			kv[1] = strings.Join(parts, "|")
		}
		if kv[0] == "LIONTREASURE_DRAW_RARE_POOL_LIMIT" {
			kv[1] = strings.TrimSuffix(strings.Repeat("0|", len(activityRewardPools["lion.rare"])), "|")
		}
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		row["extendParam"] = "0"
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"] = int64(204)
		row["param"] = "4"
		if row["id"] != int64(2) {
			row["shopType"] = int64(203)
			row["name"] = map[int64]string{1: "每日赠礼", 3: "夺宝小礼包", 4: "夺宝中礼包", 5: "夺宝大礼包"}[row["id"].(int64)]
		}
	}
}
