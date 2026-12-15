package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

func fairyRabbitDefinition() ActivityDefinition {
	return activityDefinitionByID(846)
}
func (e *Engine) decorateFairyRabbit(r *storage.Role, d ActivityDefinition, detail map[string]any) error {
	if d.ID != 846 {
		return nil
	}
	s, err := e.rabbitState(r)
	if err != nil {
		return err
	}
	player, _ := json.Marshal(rabbitView(s))
	detail["playerData"] = string(player)
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	cells := []string{}
	circles := []string{}
	for i := int64(0); i < 36; i++ {
		kind := 101
		if rabbitEye(i) {
			kind = 103
		}
		cells = append(cells, fmt.Sprintf("%d|1", kind))
	}
	for c := int64(1); c <= 3; c++ {
		ids := []string{}
		for i := int64(0); i < 36; i++ {
			if rabbitCircle(i) == c {
				ids = append(ids, fmt.Sprint(i))
			}
		}
		circles = append(circles, fmt.Sprintf("%d=%s", c, strings.Join(ids, "|")))
	}
	stages := []any{}
	for f := int64(1); f <= 3; f++ {
		stages = append(stages, map[string]any{"id": f, "template": int64(1), "cost": int64(1), "isShow": true, "rewards": activityPoolString("rabbit.big", ";"), "rewardGroup": "1", "expectation": int64(36)})
	}
	raw, _ := json.Marshal(map[string]any{"stage": stages, "template": []any{map[string]any{"id": int64(1), "template": strings.Join(cells, ";"), "circleTag": strings.Join(circles, ";"), "upgradeWeight": "1=1;2=1|0;3=1|0|0"}}, "rewards": []any{map[string]any{"id": int64(1), "rewardGroup": int64(1), "weight": activityRewardPools["rabbit.common"][0].Weight, "reward": activityPrizeString(activityRewardPools["rabbit.common"][0].Rewards, "|")}}})
	cfg["uniqueConfig"] = string(raw)
	params := []any{}
	for _, kv := range [][2]string{{"FAIRYRABBIT_DRAW_ITEM_ID", "101000"}, {"FAIRYRABBIT_COST_ITEM_ID", "101000|100000"}, {"score_id", "100000"}, {"FAIRYRABBIT_DRAW_SKIP_ANIM", "5"}, {"FAIRYRABBIT_DRAW_ONE_KEY_DRAW", "10"}, {"FAIRYRABBIT_RESET", "2"}, {"FAIRYRABBIT_DEVIATION_NUM", "0=1"}, {"FAIRYRABBIT_DEVIATION_DRAW", "0|0|0"}, {"SHOOT_SHOW_MATE_SKIN", "0"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"] = int64(357)
		if row["id"].(int64) == 2 {
			row["shopType"] = int64(356)
		}
	}
	return nil
}
