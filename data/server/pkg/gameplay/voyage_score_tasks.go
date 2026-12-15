package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/voyage_score_tasks.json
var voyageScoreTaskJSON []byte
var voyageScoreTasks = func() struct {
	Version       int
	Targets, Jade []int64
} { var c struct {
	Version       int
	Targets, Jade []int64
}; if err := json.Unmarshal(voyageScoreTaskJSON, &c); err != nil {
	panic(err)
}; if c.Version != 1 || len(c.Targets) != len(c.Jade) {
	panic("invalid voyage score tasks")
}; return c }()

func voyageScoreTaskDefinition(d ActivityDefinition) ActivityDefinition {
	if d.ID != VoyageBuildActivityID {
		return d
	}
	d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
	for i, target := range voyageScoreTasks.Targets {
		d.Conditions = append(d.Conditions, ActivityObjective{ID: 52001 + int64(i), Type: 52, SourceID: 52000, Target: target, Normal: ActivitySlots{{{101000, voyageScoreTasks.Jade[i]}}}})
	}
	return d
}
