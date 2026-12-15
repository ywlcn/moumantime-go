package gameplay

import "fmt"

func EvergrandeLocalDefinition() ActivityDefinition {
	return activityDefinitionByID(865)
}

// ApplyEvergrandeLocalDetail supplies the exact parameter names consumed by the
// original activity type 223; amounts remain documented local rules.
func (e *Engine) ApplyEvergrandeLocalDetail(d ActivityDefinition, detail map[string]any) {
	if d.ID != 865 {
		return
	}
	rules := e.EvergrandeLocalRules()
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, p := range [][2]string{{"ADD_BID_COUNT_ITEM", "156107"}, {"SINGLE_BID_RATIO", "100"}, {"DAILY_BID_COUNT", fmt.Sprint(rules.DailyCount)}, {"BID_OPEN_HOUR", "0|86400"}, {"UNION_LAND_BID_COUNT_LIMIT", fmt.Sprint(rules.MemberLimit)}, {"BID_DURATION", fmt.Sprint(rules.Duration)}, {"OPEN_HOUR", "0|24"}, {"FUND_ADD_BID_COUNT", "0"}, {"BUFF_DURING_DAY", "1"}, {"BUFF_BONUS_RATE", "10"}, {"BUFF_LEVEL_REWARD_PARAM", "1:1"}, {"EVERGRANDE_HOSTING_LIMIT", fmt.Sprint(rules.MemberLimit)}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	cc["paramConfig"] = params
	for _, raw := range cc["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		row["extendParam"] = "1"
		row["title"] = "接谈奖励"
	}
}
