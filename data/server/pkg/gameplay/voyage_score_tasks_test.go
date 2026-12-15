package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestVoyageScoreTasksSameServerAndReceipts(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	actors := []*storage.Role{}
	for i := int64(0); i < 3; i++ {
		r := &storage.Role{ID: 9900 + i, Account: "voyage", Attributes: map[string]any{}}
		r.Set(Key(2004, 5033), 1)
		r.Set(1061, 1)
		r.Set(Key(13005, 110195), 1)
		if _, err := e.VoyageBuild(r, "usrHammer", nil); err != nil {
			t.Fatal(err)
		}
		actors = append(actors, r)
	}
	actor := actors[0]
	actors[2].Set(1061, 2)
	if _, err := e.VoyageBuild(actor, "enter", append(actors, actors[1])); err != nil {
		t.Fatal(err)
	}
	p, _ := e.activityProgress(actor, 850)
	if p.Progress[52000] != 2 {
		t.Fatal("same-server or dedup total", p.Progress)
	}
	if _, err := e.GenericActivityClaim(actor, 850, []int64{52001, 52002}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityClaim(actor, 850, []int64{52003}, false); !IsRefusal(err) {
		t.Fatal("unearned score", err)
	}
	raw, _ := json.Marshal(actor)
	var reload storage.Role
	json.Unmarshal(raw, &reload)
	if _, err := e.GenericActivityClaim(&reload, 850, []int64{52001}, false); !IsRefusal(err) {
		t.Fatal("duplicate after reload", err)
	}
}
