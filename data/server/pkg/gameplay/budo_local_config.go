package gameplay

import (
	"encoding/json"
	"fmt"
)

// BudoLocalTimes is the single time table used by producer and native detail.
// Static client assets contain no original live-ops AskWay time rows.
func BudoLocalTimes(begin int64) []map[string]any {
	rows := []map[string]any{}
	for day := int64(1); day <= 4; day++ {
		for phase := int64(0); phase < 4; phase++ {
			rows = append(rows, map[string]any{"id": day*10 + phase, "type": day, "beginTime": begin + day*86400 + phase*3600, "durTime": 60})
		}
		if day == 4 {
			for phase := int64(4); phase < 6; phase++ {
				rows = append(rows, map[string]any{"id": day*10 + phase, "type": day, "beginTime": begin + day*86400 + phase*3600, "durTime": 60})
			}
		}
	}
	return rows
}
func budoRoundEnd(begin, round int64) int64 {
	if round <= 3 {
		return begin + round*86400 + 4*3600
	}
	return begin + 4*86400 + (round)*3600
}
func BudoLocalDefinition() ActivityDefinition {
	return activityDefinitionByID(BudoActivityID)
}
func (e *Engine) ApplyBudoLocalDetail(d ActivityDefinition, detail map[string]any) {
	if d.ID != BudoActivityID {
		return
	}
	begin, _, _ := e.activityPeriod()
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	cc["rankConfig"] = genericRankConfig(BudoActivityID, 801)
	minLv, maxLv := int64(9007199254740991), int64(0)
	for _, row := range e.Config.Tables["Leader"] {
		minLv = min(minLv, row.N("tid"))
		maxLv = max(maxLv, row.N("tid"))
	}
	raw, _ := json.Marshal(map[string]any{"timeConfigList": BudoLocalTimes(begin), "matchConfigList": []any{map[string]any{"id": 1, "name": "武道", "minLv": minLv, "maxLv": maxLv, "minPower": 0, "maxPower": 9007199254740991, "limit": 64}}})
	dc["uniqueConfig"] = string(raw)
	params := []any{}
	for _, p := range [][2]string{{"ASKWAY_STAGE_1_DURATION", "1440"}, {"ASKWAY_STAGE_1_RANK_DURATION", "60"}, {"ASKWAY_STAGE_1_FREE_TIMES", "5"}, {"ASKWAY_STAGE_1_TICKET_PURCHASE_CAP", "10"}, {"ASKWAY_STAGE_1_BATTLELOG_MAXNUM", "100"}, {"ASKWAY_ACHIEVEMENT_INIT_TITLE", "初入武道"}, {"ASKWAY_STAGE_1_FREE_REFRESH", "100"}, {"ASKWAY_STAGE_1_PAID_REFRESH", "100"}, {"ASKWAY_STAGE_1_PAID_REFRESH_PRICE", "0"}, {"ASKWAY_STAGE_1_TICKET_PRICE", "10|10|10|10|10|10|10|10|10|10"}, {"ASKWAY_STAGE_1_FREE_GAIN_TIME", "3600"}, {"EXCHANGE_SCORE_ITEM_ID", "101000"}, {"ASKWAY_STAGE_1_WIN_REWARD", "101000=1"}, {"ASKWAY_STAGE_1_FAIL_REWARD", "100000=100"}, {"ASKWAY_STAGE_1_BATTLE_ITEM_ID", "137020"}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	cc["paramConfig"] = params
	dc["md5"] = fmt.Sprintf("budo-local-v1-%d", begin)
}
