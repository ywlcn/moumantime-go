package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

func treasureHuntingDefinition() ActivityDefinition {
	return activityDefinitionByID(848)
}
func (e *Engine) decorateTreasureHunting(r *storage.Role, d ActivityDefinition, detail map[string]any) error {
	if d.ID != 848 {
		return nil
	}
	s, err := e.huntingState(r)
	if err != nil {
		return err
	}
	player, _ := json.Marshal(huntingView(s))
	detail["playerData"] = string(player)
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	cells := []string{}
	eyes := []string{}
	for i := int64(0); i < 36; i++ {
		kind := 101
		if huntingBig(i) {
			kind = 102
		}
		if huntingEye(i) != 0 {
			kind = 103
			// The original parser treats the literal "0" as an empty array.
			// A leading zero preserves cell 0 without adding an effect target.
			eyes = append(eyes, fmt.Sprintf("%02d", i))
		}
		cells = append(cells, fmt.Sprintf("%d|1", kind))
	}
	stages := []any{}
	for _, stage := range huntingStages {
		custom, fixed := activityPoolString("hunting.big", "|"), ""
		if !stage.Custom {
			custom = ""
			fixed = activityPrizeString(activityRewardPools["hunting.big"][stage.BigIndex].Rewards, "|")
		}
		stages = append(stages, map[string]any{"id": stage.ID, "template": int64(1), "cost": stage.Cost, "fixRewards": fixed, "customRewards": custom, "rewardGroup": int64(1)})
	}
	raw, _ := json.Marshal(map[string]any{"stage": stages, "template": []any{map[string]any{"id": int64(1), "template": strings.Join(cells, ";"), "eyeEffect": strings.Join(eyes, ";")}}, "rewards": []any{map[string]any{"id": int64(1), "rewardGroup": int64(1), "weight": activityRewardPools["hunting.common"][0].Weight, "reward": activityPrizeString(activityRewardPools["hunting.common"][0].Rewards, "|")}}})
	cfg["uniqueConfig"] = string(raw)
	params := []any{}
	for _, kv := range [][2]string{{"SHOOT_ITEM_COST", "142102"}, {"score_id", "142101"}, {"SHOW_SKIN_FIGURE", ""}, {"SHOW_SKIN_FIGURE_JUMP", ""}, {"SHOOT_SHOW_MATE_SKIN", "0"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"] = int64(244)
	}
	return nil
}
