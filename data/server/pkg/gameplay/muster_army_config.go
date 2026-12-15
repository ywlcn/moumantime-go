package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

func musterArmyDefinition() ActivityDefinition {
	return activityDefinitionByID(843)
}
func decorateMusterArmy(d ActivityDefinition, detail map[string]any) {
	if d.ID != 843 {
		return
	}
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	levels := []any{}
	for i := int64(1); i <= 10; i++ {
		// Native soldierAgeIcon/104..404 starts at age 4; age 1 has no
		// manifest entries and makes every ordinary board piece request a 404.
		levels = append(levels, map[string]any{"level": i, "needMorale": i * 100, "age": int64(4), "soldierspine": int64(4)})
	}
	unique := map[string]any{"levels": levels, "quests": []any{map[string]any{"id": int64(101), "lineup": int64(101), "limit": int64(30), "item": "135003=1"}}, "draws": musterDrawConfig()}
	raw, _ := json.Marshal(unique)
	cfg["uniqueConfig"] = string(raw)
	params := []any{}
	for _, kv := range [][2]string{{"MUSTER_ARMY_DEFAULT_ENERGY", "120"}, {"MUSTER_ELIMINATE_SCORE_PRAM", "1"}, {"MUSTER_COST_ENERGY_PARAM", "1|10|30"}, {"MUSTER_MULTI_UNLOCK_SCORE", "100|300"}, {"MUSTER_ARMY_SCORE", "0=9007199254740000"}, {"MUSTER_ARMY_RATE", "0=1000"}, {"MUSTER_GAME_HOUR", "0|24"}, {"MUSTER_GAME_REBATE", "1000|1000|1000"}, {"MUSTER_DEFAULT_UNLOCK_QUEST", "101"}, {"MUSTER_GAME_BOX_REWARDS", "101000=1"}, {"MUSTER_GAME_QIGUAN_UNLOCK_COND", "0"}, {"MUSTER_GAME_QIGUAN_UNLOCK_COND_30", "0"}, {"EXTRA_ARMY_MORALE_BUY_FUND", "0"}, {"SOLDIERSTAGE_DRAW_ITEM_ID", "135003"}, {"SOLDIERSTAGE_DRAW_ITEM_COUNT", "1"}, {"SOLDIERSTAGE_DRAW_ISFIVE", "1"}, {"SOLDIERSTAGE_DRAW_FIVE", "0"}, {"SOLDIERSTAGE_SAVE_NUM", "0"}, {"SOLDIERSTAGE_SAVE_CORE_NUM", "0"}, {"SOLDIERSTAGE_DRAW_NOTICE", "0"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range params {
		p := raw.(map[string]any)
		if p["param"] == "SOLDIERSTAGE_SAVE_NUM" {
			p["value"] = fmt.Sprint(musterDrawCatalog.Guarantee)
		}
	}
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		if row["conditionId"].(int64) == 1 {
			row["type"] = int64(122)
			row["extendParam"] = "1|1"
		} else {
			row["type"] = int64(136)
			row["extendParam"] = "3|0"
		}
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)
		mall := row["mallTempMsg"].(map[string]any)
		mall["shopType"] = int64(232)
		if id := mall["id"].(int64); id >= 3 {
			row["fundParam"] = fmt.Sprintf("%d|122|5|1", id-2)
		}
	}
}
func (e *Engine) MusterArmyCondition(r *storage.Role, kind int64) (int64, error) {
	if Get(r, Key(2004, 5022)) == 0 {
		return 0, nil
	}
	start, end, show := e.activityPeriod()
	now := e.Sec()
	if now < start || now >= show {
		return 0, nil
	}
	if kind == 216 {
		if now < end {
			return 1, nil
		}
		return 0, nil
	}
	st, err := e.musterState(r, false)
	if err != nil {
		return 0, err
	}
	if !st.Initialized {
		return 0, nil
	}
	switch kind {
	case 217:
		return musterLevel(st.Morale) - int64(len(st.Boxes)), nil
	case 220:
		if now < end && st.Morale >= 100 {
			return 1, nil
		}
	}
	return 0, nil
}

// Original MusterArmyDt exposes only these two dirty preference fields.
func (e *Engine) MusterArmyUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 843); err != nil {
		return err
	}
	if (id != 1149 && id != 2149) || value < 0 || value > 1 {
		return Deny("invalid muster UI preference")
	}
	r.Set(id, value)
	return nil
}
