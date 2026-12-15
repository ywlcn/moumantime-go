package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeaTreasureTasksActualRollDailyResetAndReload(t *testing.T) {
	e, r := seaTreasureFixture(t)
	d, err := e.genericDefinition(r, 832)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Conditions) != 18 {
		t.Fatal("task catalog not complete")
	}
	if _, err = e.GenericActivityClaim(r, 832, []int64{21000}, false); err == nil {
		t.Fatal("premature task claim")
	}
	seaTreasureChoose(t, e, r)
	if _, err = e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{21000, 21100} {
		if _, err = e.GenericActivityClaim(r, 832, []int64{id}, false); err != nil {
			t.Fatal(id, err)
		}
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(&restored, 832, []int64{21100}, false); err == nil {
		t.Fatal("reload repeated daily claim")
	}
	now := e.Now()
	e.Now = func() time.Time { return now.Add(24 * time.Hour) }
	if _, err = e.GenericActivityClaim(&restored, 832, []int64{21100}, false); err == nil {
		t.Fatal("yesterday progress reused")
	}
	if _, err = e.SeaTreasure(&restored, 832, "explore", seaTestNonce, 3, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(&restored, 832, []int64{21100}, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(&restored, 832, []int64{21000}, false); err == nil {
		t.Fatal("weekly receipt cleared by day reset")
	}
	detail, err := e.GenericActivityDetail(&restored, 832)
	if err != nil {
		t.Fatal(err)
	}
	rows := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["conditionConfig"].([]any)
	daily := 0
	for _, raw := range rows {
		if raw.(map[string]any)["refresh"] == 1 {
			daily++
		}
	}
	if daily != 6 {
		t.Fatal("missing native daily task classification", daily)
	}
}
