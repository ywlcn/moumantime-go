package gameplay

import (
	"encoding/json"
	"fmt"
)

const LuckCardActivityID int64 = 857

var luckCardIDs = []int64{11001, 11002, 11003, 11004, 11005, 12001, 12002, 12003, 12004, 12005, 13001, 13002, 13003, 13004, 13005, 21001, 21002, 21003, 21004, 21005, 21006, 21007, 21008, 22001, 22002, 22003, 22004, 22005, 22006, 22007, 22008, 23001, 23002, 23003, 23004, 23005, 23006, 23007, 23008, 31001, 31002, 31003, 31004, 31005, 31006, 31007, 31008, 31009, 31010, 31011, 31012, 31013, 31014, 32001, 32002, 32003, 32004, 32005, 32006, 32007, 32008, 32009, 32010, 32011, 32012, 32013, 32014, 33001, 33002, 33003, 33004, 33005, 33006, 33007, 33008, 33009, 33010, 33011, 33012, 33013, 33014, 41001, 41002, 41003, 41004, 42001, 42002, 42003, 42004, 43001, 43002, 43003, 43004, 51001, 51002, 52001, 52002, 53001, 53002}

func luckCardValid(id int64) bool {
	for _, n := range luckCardIDs {
		if n == id {
			return true
		}
	}
	return false
}
func luckCardGroup(id int64) int64 { return id / 1000 }
func luckCardDefinition() ActivityDefinition {
	return activityDefinitionByID(857)
}
func decorateLuckCard(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, v := range [][2]string{{"rate1", "100"}, {"value1", "20"}, {"unlockAward1", "5"}, {"rate2", "200"}, {"value2", "50"}, {"unlockAward2", "15"}, {"LUCKCARD_JUMPANI_NUM", "5"}, {"LUCKCARD_CHANGE_DAY_MAX", "10"}, {"LUCKCARD_CHANGE_ALL_MAX", "50"}, {"LUCKCARD_CHANGE_SHOW_MAX", "10"}, {"LUCKCARD_CHANGE_LOG_MAX", "50"}, {"LUCKCARD_CHANGE_LIST_MAX", "20"}} {
		params = append(params, map[string]any{"param": v[0], "value": v[1]})
	}
	cc["paramConfig"] = params
	cards, sets, qualities, tasks := []any{}, []any{}, []any{}, []any{}
	for _, id := range luckCardIDs {
		q, typ := id/10000, id/1000%10
		name := []string{"", "珍馐", "风俗", "美景"}[typ]
		cards = append(cards, map[string]any{"id": id, "type": typ, "quality": q, "comboID": luckCardGroup(id), "name": fmt.Sprintf("%s·%d", name, id%1000), "desc": "收集吉卡，点亮图鉴，集齐套组兑换奖励。", "rewards": fmt.Sprintf("101000=%d", q)})
	}
	for q := int64(1); q <= 5; q++ {
		qualities = append(qualities, map[string]any{"id": q, "name": []string{"", "翠绿", "湛蓝", "珍紫", "耀橙", "绯红"}[q], "weight": []int64{0, 50, 25, 15, 8, 2}[q], "change": fmt.Sprint(q)})
		for typ := int64(1); typ <= 3; typ++ {
			sets = append(sets, map[string]any{"id": q*10 + typ, "name": fmt.Sprintf("%s图册·%d", []string{"", "珍馐", "风俗", "美景"}[typ], q), "limit": 5, "rewards": fmt.Sprintf("101000=%d", q*10)})
		}
	}
	for day := int64(1); day <= 6; day++ {
		tasks = append(tasks, map[string]any{"id": day, "day": day, "ui": "main.Home", "show": "skepkg/ageman/fm1", "scale": 80, "pos": "400,700", "dialog": "一声爆竹迎新岁，赠你福气集吉卡。|愿你集齐吉图，福运常伴。", "desc": "与来访者交谈领取爆竹"})
	}
	raw, _ := json.Marshal(map[string]any{"cardSubdueConfigData": cards, "qualityConfigData": qualities, "cardSetConfigData": sets, "taskConfigData": tasks})
	dc["uniqueConfig"] = string(raw)
}
