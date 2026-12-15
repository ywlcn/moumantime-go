package gameplay

import (
	"encoding/json"
	"strings"
)

const LaurelActivityID int64 = 868

// Local compatibility rules: a single prayer costs one original ticket; the
// native "ten" flag is labelled five prayers by this client and scales by five.
func LaurelDefinition() ActivityDefinition {
	return activityDefinitionByID(LaurelActivityID)
}

func DecorateLaurelDetail(d ActivityDefinition, detail map[string]any) {
	if d.ID != LaurelActivityID {
		return
	}
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	fixed := []string{}
	rewards := []any{}
	for q := int64(1); q <= 5; q++ {
		fixed = append(fixed, activityPrizeString(activityRewardPools["laurel.coins"][q-1].Rewards, "|"))
		rewards = append(rewards, map[string]any{"id": q, "quality": q, "weight": activityRewardPools["laurel.quality"][q-1].Weight, "reward": activityPrizeString(activityRewardPools["laurel.quality"][q-1].Rewards, "|")})
	}
	params := []any{}
	for _, kv := range [][2]string{
		{"OSMANTHUS_LOTTERY_COST", "110356=1|110356=5"},
		{"OSMANTHUS_RECORD_SUP", "100"}, {"OSMANTHUS_RECORD_SHOW_TIME", "604800"},
		{"OSMANTHUS_FIXED_REWARD", strings.Join(fixed, ";")},
		{"OSMANTHUS_EXCHANGE_SCORE_ITEM_ID", "110355"}, {"score_id", "110355"},
		{"SHOOT_SHOW_MATE_SKIN", "0"}, {"UNION_GIFT_VALUE", "0|0"},
	} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	raw, _ := json.Marshal(map[string]any{"rewardConfig": rewards})
	cfg["uniqueConfig"] = string(raw)
	for _, raw := range common["conditionConfig"].([]any) {
		raw.(map[string]any)["extendParam"] = "3|1"
		raw.(map[string]any)["type"] = int64(385)
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"], row["param"] = int64(303), "2|0|0"
		if row["id"].(int64) == 3 {
			row["shopType"], row["param"] = int64(304), "1|0|0"
		}
	}
}
