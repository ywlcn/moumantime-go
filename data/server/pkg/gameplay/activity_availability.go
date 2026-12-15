package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/activity_availability.json
var activityAvailabilityJSON []byte

// ProductionActivityClosures is copied for each host. Unit fixtures can keep
// testing closed game rules without changing the production opening policy.
func ProductionActivityClosures() map[int64]bool {
	var catalog struct {
		Closed []struct {
			ID   int64
			Name string
		}
	}
	if err := json.Unmarshal(activityAvailabilityJSON, &catalog); err != nil {
		panic(err)
	}
	closed := map[int64]bool{}
	for _, row := range catalog.Closed {
		if row.ID <= 0 || row.Name == "" || closed[row.ID] {
			panic("invalid activity availability")
		}
		closed[row.ID] = true
	}
	return closed
}

func (e *Engine) ActivityClosed(id int64) bool { return e != nil && e.ClosedActivities[id] }

func (e *Engine) availableActivityMains(rows []any) []any {
	result := make([]any, 0, len(rows))
	for _, raw := range rows {
		row := raw.(map[string]any)
		id, _ := row["activityId"].(int64)
		if e.activityShown(id) {
			result = append(result, raw)
		}
	}
	return result
}
