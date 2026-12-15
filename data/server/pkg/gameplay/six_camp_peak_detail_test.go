package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampPeakDetailIndependentConfig(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }}
	r := &storage.Role{ID: 1, Account: "peak-config-offline", Attributes: map[string]any{}}
	if _, err = e.ActivityDetail(r, 815); !IsRefusal(err) {
		t.Fatal("locked accepted", err)
	}
	r.Set(Key(2004, 1034), 1)
	before, _ := json.Marshal(r)
	var expected storage.Role
	if err = json.Unmarshal(before, &expected); err != nil {
		t.Fatal(err)
	}
	// Detail now projects the peak-only cumulative merit for its four achievements.
	// Every other attribute and all normal-mode private state must remain untouched.
	expected.Set(Key(16063, 8151280), 0)
	before, _ = json.Marshal(&expected)
	d, err := e.ActivityDetail(r, 815)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("detail mutated unrelated role state")
	}
	row := d.(map[string]any)
	common := row["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	main := common["mainConfig"].(map[string]any)
	if main["activityId"] != int64(815) || main["type"] != 227 {
		t.Fatal(main)
	}
	unique := map[string]any{}
	if err = json.Unmarshal([]byte(row["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &unique); err != nil {
		t.Fatal(err)
	}
	periods := unique["sixCampPeriodConfigs"].([]any)
	if len(periods) != 4 {
		t.Fatal(periods)
	}
	if len(common["conditionConfig"].([]any)) != len(sixCampMeritThresholds)+3 {
		t.Fatal("missing independent peak achievement or prediction tiers")
	}
	if len(r.Data) > 0 {
		t.Fatal("normal activity state created")
	}
	if p := os.Getenv("SIX_PEAK_DETAIL_FIXTURE"); p != "" {
		raw, _ := json.Marshal(map[string]any{"detail": d, "main": e.SixCampPeakMain()})
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
