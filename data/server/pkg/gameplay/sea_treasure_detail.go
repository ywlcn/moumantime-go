package gameplay

import (
	"encoding/json"
	"fmt"
	"strings"
)

func decorateSeaTreasureDetail(d ActivityDefinition, detail map[string]any) error {
	if d.ID != SeaTreasureActivityID {
		return nil
	}
	cells, qualities := []string{}, []string{}
	for pos := int64(0); pos < 24; pos++ {
		v := seaTreasureCell(pos)
		value := "0=0"
		if pos == 6 || pos == 18 {
			value = "-1=0"
		} else if v.Item > 0 {
			value = fmt.Sprintf("%d=%d", v.Item, v.Count)
		}
		cells = append(cells, value)
		qualities = append(qualities, "1")
	}
	draw := []any{map[string]any{"id": 1, "round": 1, "reward": strings.Join(cells, "|"), "rewardType": strings.Join(qualities, "|"), "cost": 1, "bonus": "105003=3", "diceReturn": 1}}
	bigSlots := []string{}
	for _, slot := range seaTreasureBig {
		bigSlots = append(bigSlots, activityPrizeString(slot, ";"))
	}
	rounds := []any{map[string]any{"id": 1, "round": 1, "reward": strings.Join(bigSlots, "|"), "weight": "1|1|1|1", "time": "1|1|1|1", "limit_optional_group": "1|1|0|0", "isShow": true}}
	unique, err := json.Marshal(map[string]any{"t_s_activity_SeaTreasure_draw": draw, "t_s_activity_SeaTreasure_round": rounds})
	if err != nil {
		return err
	}
	dc := detail["detailConfig"].(map[string]any)
	dc["md5"] = fmt.Sprint(dc["md5"]) + "-sea-v1"
	dc["uniqueConfig"] = string(unique)
	common := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, v := range [][2]string{{"SEATREASURE_DRAW_ITEM_ID", "105001"}, {"SEATREASURE_COST_ITEM_ID", "105002|105003"}, {"score_id", "105005"}, {"SEATREASURE_DRAW_SKIP_ANIM", "3"}, {"SEATREASURE_DRAW_ONE_KEY_DRAW", "5"}, {"SEATREASURE_DRAW_SCORE_NUM", "1"}} {
		params = append(params, map[string]any{"param": v[0], "value": v[1]})
	}
	common["paramConfig"] = params
	for _, m := range common["mallConfig"].([]any) {
		row := m.(map[string]any)
		temp := row["mallTempMsg"].(map[string]any)
		id := temp["id"].(int64)
		typ := 342
		if id == 1 {
			typ = 343
		} else if id == 2 {
			typ = 351
		}
		temp["shopType"] = typ
		if id == 1 {
			temp["name"] = "星盘补给"
		} else if id == 2 {
			temp["name"] = "每日星盘"
		} else {
			temp["name"] = "寻宝兑换"
		}
	}
	return nil
}
