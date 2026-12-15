package gameplay

import "shiguang/pkg/storage"

// Actor-only changes must not overwrite alliance conditions with a zero world.
// Alliance data is refreshed by the transactional detail/claim wrapper.
func (e *Engine) appendExpandedTaskPush(r *storage.Role, list []any) []any {
	seen := map[int64]bool{}
	for _, group := range expandedTasks {
		id := group.Activity
		if seen[id] || !e.rotationAllows(id) || !e.expandedTaskUnlocked(r, id) {
			continue
		}
		seen[id] = true
		configs, data, err := e.ExpandedActivityTaskConditions(nil, r, id)
		if err != nil {
			continue
		}
		allowed := map[int64]bool{}
		for _, raw := range configs {
			row := raw.(map[string]any)
			if id != 818 || row["type"] != int64(582) {
				allowed[row["conditionId"].(int64)] = true
			}
		}
		filtered := []any{}
		for _, raw := range data {
			if allowed[raw.(map[string]any)["conditionId"].(int64)] {
				filtered = append(filtered, raw)
			}
		}
		merged := false
		for _, raw := range list {
			row := raw.(map[string]any)
			if row["activityId"] == id {
				row["conditionDataList"] = append(row["conditionDataList"].([]any), filtered...)
				merged = true
				break
			}
		}
		if !merged {
			list = append(list, map[string]any{"activityId": id, "conditionDataList": filtered})
		}
	}
	return list
}
