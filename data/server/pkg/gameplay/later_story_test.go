package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestLaterStoryCollectionAndOldRewards(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 14)
	for _, row := range cfg.Tables["Build"] {
		if row.N("type") != 1 {
			continue
		}
		id := row.N("tid")
		if _, err := e.Collect(r, []int64{id}, []int64{1}); err == nil {
			t.Fatal("locked collection accepted")
		}
		r.Set(Key(3020, id), 1)
		kind, args := Args(row["unlock_con"])
		if kind == 5 {
			r.Set(Key(1012, gameconfig.Number(args[0])), 1)
		}
		before := Get(r, Key(13005, row.N("res_tid")))
		if _, err := e.Collect(r, []int64{id}, []int64{1}); err != nil {
			t.Fatalf("build %d: %v", id, err)
		}
		if Get(r, Key(13005, row.N("res_tid")))-before != cfg.Get("Leader", 14).N("collect_rate") {
			t.Fatal("wrong collection resource or amount")
		}
	}
	for _, id := range []int64{201, 999999} {
		r.Set(Key(3020, id), 1)
		if _, err := e.Collect(r, []int64{id}, []int64{1}); err == nil {
			t.Fatal("invalid collection accepted")
		}
	}
	// Old passed chapter with one unclaimed task, one claimed, and one incomplete.
	r.Set(31010, 7)
	r.Set(Key(27010, 10801), 2)
	r.Set(Key(27010, 10802), 3)
	r.Set(Key(27010, 10803), 1)
	r.Set(Key(27010, 10901), 2) // Future chapter must not be auto-claimed.
	before := Get(r, Key(13005, 116001))
	if err := e.reconcileStoryTaskRewards(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 116001)) != before+50 || Get(r, Key(27010, 10803)) != 1 || Get(r, Key(27010, 10901)) != 2 {
		t.Fatal("historical recovery wrong")
	}
	b, _ := json.Marshal(r)
	var loaded storage.Role
	if err := json.Unmarshal(b, &loaded); err != nil {
		t.Fatal(err)
	}
	if err := e.reconcileStoryTaskRewards(&loaded); err != nil {
		t.Fatal(err)
	}
	if Get(&loaded, Key(13005, 116001)) != before+50 {
		t.Fatal("relogin duplicated reward")
	}
	for _, row := range cfg.Tables["ComTask"] {
		if row.N("lib") < 1007 || row.N("lib") > 1010 {
			continue
		}
		if _, err := e.Check(r, row["need_con"], 0); err != nil {
			t.Errorf("task %d: %v", row.N("tid"), err)
		}
	}
}
