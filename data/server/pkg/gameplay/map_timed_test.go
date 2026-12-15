package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTimedMapAppointLifecycleAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 16, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	if !IsRefusal(e.TriggerTime(r, 1)) {
		t.Fatal("locked module")
	}
	r.Set(Key(2004, 51), 1)
	if err = e.TriggerTime(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6010, 1001)) != 1 {
		t.Fatal("no event")
	}
	if err = e.TriggerTime(r, 1); err != nil {
		t.Fatal("repeat trigger", err)
	}
	if Get(r, Key(6010, 1002)) != 0 {
		t.Fatal("duplicate spawned")
	}
	if !IsRefusal(e.TriggerTime(r, 2)) {
		t.Fatal("future slot")
	}
	var giant int64
	for _, g := range cfg.Tables["Giant"] {
		if g.N("soldier_type") == 1 {
			giant = g.N("tid")
			break
		}
	}
	if !IsRefusal(e.StartMapAppoint(r, 1001, []int64{giant})) {
		t.Fatal("unowned giant")
	}
	r.Set(Key(1022, giant), 1)
	if !IsRefusal(e.StartMapAppoint(r, 1001, []int64{giant, giant})) {
		t.Fatal("duplicate giant")
	}
	if err = e.StartMapAppoint(r, 1001, []int64{giant}); err != nil {
		t.Fatal(err)
	}
	if !IsRefusal(e.MapState(r, 1001, 3)) {
		t.Fatal("early completion")
	}
	if _, err = e.CommitMapAppoint(r, 1001); !IsRefusal(err) {
		t.Fatal("early claim", err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	r = &storage.Role{}
	if err = json.Unmarshal(data, r); err != nil {
		t.Fatal(err)
	}
	now = now.Add(600 * time.Second)
	if err = e.MapState(r, 1001, 3); err != nil {
		t.Fatal(err)
	}
	award, err := e.CommitMapAppoint(r, 1001)
	if err != nil {
		t.Fatal(err)
	}
	if len(award.IDs) != 2 || award.Counts[0] != 5 || award.Counts[1] != 5 {
		t.Fatal("best award", award)
	}
	if Get(r, Key(16010, giant)) != 0 || Get(r, Key(6010, 1001)) != 4 {
		t.Fatal("completion did not release giant")
	}
	if _, err = e.CommitMapAppoint(r, 1001); !IsRefusal(err) {
		t.Fatal("duplicate claim", err)
	}
	if err = e.TriggerTime(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6010, 1001)) != 4 {
		t.Fatal("replayed slot reset claimed event")
	}
	now = now.Add(12 * time.Hour)
	if err = e.TriggerTime(r, 7); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6010, 1001)) != 1 || Get(r, Key(23010, 1001)) != 0 {
		t.Fatal("next slot did not reset")
	}
}
