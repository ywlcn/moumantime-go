package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

func kyotoDefinition() ActivityDefinition {
	return activityDefinitionByID(845)
}
func (e *Engine) decorateKyoto(r *storage.Role, d ActivityDefinition, detail map[string]any) error {
	if d.ID != 845 {
		return nil
	}
	view, err := e.KyotoView(r)
	if err != nil {
		return err
	}
	player, _ := json.Marshal(view)
	detail["playerData"] = string(player)
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	monsters := []any{}
	actions := []any{}
	choices := []string{}
	for j, row := range activityRewardPools["kyoto.choice"] {
		p := row.Rewards[0]
		choices = append(choices, fmt.Sprintf("%d#%d=%d,-1,0,0", j+1, p.Item, p.Count))
	}
	for i := int64(1); i <= 3; i++ {
		monsters = append(monsters, map[string]any{"id": 100 + i, "area": int64(1), "level": i, "type": 100 + i, "name": "556", "num": int64(1), "hp": int64(3), "award": strings.Join(choices, "|"), "randomAward": "0"})
		actions = append(actions, map[string]any{"id": i, "area": int64(1), "move": fmt.Sprint(i), "recover": int64(1), "actionData": fmt.Sprintf("%d|90", i), "time": int64(3)})
	}
	scores := []string{}
	for i := 0; i < 10; i++ {
		scores = append(scores, activityPrizeString(activityRewardPools["kyoto.shot"][0].Rewards, "|"))
	}
	raw, _ := json.Marshal(map[string]any{"areaConfig": []any{map[string]any{"area": int64(1), "id": int64(1), "name": "556", "num": "101000=1", "score": strings.Join(scores, "|")}}, "monsterConfig": monsters, "actionConfig": actions})
	cfg["uniqueConfig"] = string(raw)
	params := []any{}
	for _, kv := range [][2]string{{"score_id", "100000"}, {"XIANGRUI_ITEM2", "101000"}, {"XIANGRUI_TEN_EXTRACT_OPEN", "10"}, {"XIANGRUI_TEN_EXTRACT_CONSUME", "10"}, {"XIANGRUI_MONSTER_HP", "3"}, {"XIANGRUI_TEN_DRAW_LIMIT", "10"}, {"XIANGRUI_DRAW_LIMIT", "30"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"] = int64(274)
		if row["id"].(int64) == 2 {
			row["param"] = "6|0|0"
		}
	}
	return nil
}
