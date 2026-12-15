package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifePracticeTaskCatalog(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 9991, Account: "practice-task", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 5150), 1)
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 814, []int64{30101}); !IsRefusal(err) {
		t.Fatal("unentered practice claimed")
	}
	if _, err := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 814, []int64{30101}); err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
	if err != nil {
		t.Fatal(err)
	}
	p.PVE = &JoyLifePVE{Missions: map[int64]*JoyLifeMission{1: {MissionID: 1, Grids: []*JoyLifeGrid{{X: 1, Y: 1, FinishStatus: 2}, {X: 1, Y: 1, FinishStatus: 2}}}}}
	if err = writePrivate(r, joyLifeStateKey, p); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ExpandedActivityTaskClaim(nil, r, 814, []int64{30402}); !IsRefusal(err) {
		t.Fatal("duplicate grid counted")
	}
	if _, err = e.ExpandedActivityTaskClaim(nil, r, 814, []int64{30401}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ExpandedActivityTaskClaim(nil, r, 814, []int64{30301}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r)
	var reloaded storage.Role
	if err = json.Unmarshal(raw, &reloaded); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ExpandedActivityTaskClaim(nil, &reloaded, 814, []int64{30301}); !IsRefusal(err) {
		t.Fatal("claim state did not reload")
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.ExpandedActivityTaskClaim(nil, &reloaded, 814, []int64{30401}); !IsRefusal(err) {
		t.Fatal("stale practice progress")
	}
}
