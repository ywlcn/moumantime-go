package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const SeasonQueryActivityID int64 = 858

func seasonQueryDefinition() ActivityDefinition {
	return activityDefinitionByID(SeasonQueryActivityID)
}
func (e *Engine) SeasonQueryProject(r *storage.Role) {
	if Get(r, Key(2004, 8021)) == 0 {
		return
	}
	season := Get(r, 1325)
	if season <= 0 || e.Config.Get("Season", season) == nil {
		r.Set(1325, 1)
	}
	r.Set(9325, SeasonQueryActivityID)
}
func (e *Engine) decorateSeasonQuery(r *storage.Role, d ActivityDefinition, detail map[string]any) {
	if d.ID != SeasonQueryActivityID {
		return
	}
	season := Get(r, 1325)
	if season <= 0 || e.Config.Get("Season", season) == nil {
		season = 1
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	common["paramConfig"] = []any{map[string]any{"param": "SEASON_NO", "value": strconv.FormatInt(season, 10)}, map[string]any{"param": "SEASON_MODULE", "value": "1|2"}, map[string]any{"param": "SHOW_STYLE", "value": "0"}}
	decorateSeasonCatalog(detail)
}
func (e *Engine) SeasonQueryEnter(r *storage.Role, id int64) (any, error) {
	if id != SeasonQueryActivityID {
		return nil, Deny("unknown season activity")
	}
	if _, er := e.genericDefinition(r, id); er != nil {
		return nil, er
	}
	e.SeasonQueryProject(r)
	allowed := map[int64]bool{}
	for _, row := range e.Config.Tables["SeasonActivityScoreType"] {
		if kind := row.N("activity_type"); kind > 0 {
			allowed[kind] = true
		}
	}
	entries := []map[string]any{}
	seen := map[string]bool{}
	for _, raw := range e.ActivityMain(r) {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		kind := gameconfig.Number(row["type"])
		child := gameconfig.Number(row["childType"])
		end := gameconfig.Number(row["endTime"]) / 1000
		begin := gameconfig.Number(row["beginTime"]) / 1000
		if !allowed[kind] || begin > e.Sec() || end <= e.Sec() {
			continue
		}
		key := fmt.Sprintf("%d:%d:%d", kind, child, end)
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, map[string]any{"activityType": kind, "childType": child, "endTime": end})
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a["activityType"].(int64) != b["activityType"].(int64) {
			return a["activityType"].(int64) < b["activityType"].(int64)
		}
		if a["childType"].(int64) != b["childType"].(int64) {
			return a["childType"].(int64) < b["childType"].(int64)
		}
		return a["endTime"].(int64) < b["endTime"].(int64)
	})
	return map[string]any{"openedActivities": entries}, nil
}
