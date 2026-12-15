package gameplay

import "testing"

func TestVoyageTaskGroupPreservesRewards(t *testing.T) {
	d := voyageBuildDefinition()
	rows := []any{}
	for _, c := range d.Conditions {
		rows = append(rows, map[string]any{"conditionId": c.ID})
	}
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{"conditionConfig": rows}}}
	decorateVoyageBuild(d, detail)
	if rows[0].(map[string]any)["extendParam2"] != "0|0|1" || rows[1].(map[string]any)["extendParam2"] != "0|0|0" {
		t.Fatal("preparation must be visible without mixing the permanent build fund into task groups")
	}
	if len(d.Conditions) != 22 || d.Conditions[0].Normal[0][0].Item != 110195 || d.Conditions[0].Normal[0][0].Count != 1 || d.Conditions[1].Target != 4 {
		t.Fatal("UI adaptation changed the existing build economy")
	}
}
