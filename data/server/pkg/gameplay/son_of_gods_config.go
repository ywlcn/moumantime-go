package gameplay

import (
	"fmt"
	"strings"
)

func sonOfGodsDefinition() ActivityDefinition {
	return activityDefinitionByID(851)
}
func (e *Engine) decorateSonOfGods(d ActivityDefinition, detail map[string]any) {
	if d.ID != 851 {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	ranks := []any{}
	for rank := int64(601); rank <= 609; rank++ {
		for i, raw := range genericRankConfig(851, rank) {
			row := raw.(map[string]any)
			row["id"] = (rank-600)*100 + int64(i)
			row["title"] = "神之子排行"
			ranks = append(ranks, row)
		}
	}
	common["rankConfig"] = ranks
	areas, titles := []string{}, []string{}
	for i := 0; i < 9; i++ {
		areas = append(areas, "1|10|100")
		title := fmt.Sprint(e.Config.Get("EgyptGod", int64(i+1))["show_title"])
		titles = append(titles, strings.Join([]string{title, title, title, title}, "|"))
	}
	params := []any{}
	for _, kv := range [][2]string{{"SONOFGODS_SETTLE_TIMES", "1"}, {"SONOFGODS_FIX_TIMES", "1"}, {"SONOFGODS_CLOSE_TIMES", "1"}, {"BLOCKLIST_TIME_OFFSET", "0"}, {"SONOFGODS_TOGGLE_EXPIRE", "60"}, {"SONOFGODS_LOCK_TIME", fmt.Sprint(6 * 24 * 60)}, {"SONOFGODS_RANK_AREA_MAX", strings.Join(areas, ";")}, {"SONOFGODS_RANK_AREA_TITLE", strings.Join(titles, ";")}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
}
