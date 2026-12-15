package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed catalogs/treasure_hunting.json
var huntingCatalogJSON []byte

type huntingStageRule struct {
	ID       int64
	Cost     int64
	Custom   bool
	BigIndex int64
}

var huntingStages = func() []huntingStageRule {
	var catalog struct {
		Version int
		Stages  []huntingStageRule
	}
	if err := json.Unmarshal(huntingCatalogJSON, &catalog); err != nil {
		panic(err)
	}
	if catalog.Version != 1 || len(catalog.Stages) < 3 {
		panic("invalid hunting catalog")
	}
	for i, stage := range catalog.Stages {
		if stage.ID != int64(i+1) || stage.Cost <= 0 || stage.Cost > 100 || stage.Custom != (i < 2) || stage.BigIndex < 0 || stage.BigIndex >= int64(len(activityRewardPools["hunting.big"])) {
			panic(fmt.Sprintf("invalid hunting stage %d", stage.ID))
		}
	}
	return catalog.Stages
}()

// The native client repeats the final configured stage. Preserve that behavior
// for existing accounts beyond the published ladder instead of resetting them.
func huntingStage(stage int64) huntingStageRule {
	if stage < 1 {
		stage = 1
	}
	if stage > int64(len(huntingStages)) {
		stage = int64(len(huntingStages))
	}
	return huntingStages[stage-1]
}
