package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBowlCycleAndTaskActivation(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 100123, Attributes: map[string]any{}}
	r.Set(Key(2004, 5065), 1)
	r.Set(24001, 1000000000)
	r.Set(Key(13005, 130001), 40)
	e.BowlDaily(r)
	if Get(r, Key(13005, 130052)) != 40 || Get(r, Key(13005, 130001)) != 0 {
		t.Fatal("legacy tokens not converted for current client")
	}
	detail, err := e.BowlDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	common := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, key := range []string{"conditionConfig", "mallConfig", "rankConfig", "lotteryConfig", "paramConfig"} {
		if _, ok := common[key].([]any); !ok {
			t.Fatalf("client activity array %s missing", key)
		}
	}
	id, _, _ := e.bowlWeek()
	if _, err = e.Bowl(r, "draw", id+1, 1); err == nil {
		t.Fatal("expired activity accepted")
	}
	if _, err = e.Bowl(r, "draw", id, 2); err == nil {
		t.Fatal("invalid draw amount accepted")
	}
	if _, err = e.Bowl(r, "ShareGame", id, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Bowl(r, "ShareGame", id, 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 2132) != 1 {
		t.Fatal("poster replay counted twice")
	}
	expected := map[int64]int64{}
	for i := 0; i < 4; i++ {
		result, err := e.Bowl(r, "draw", id, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.([]bowlNotice)) != 10 {
			t.Fatal("missing draw result")
		}
		for _, notice := range result.([]bowlNotice) {
			expected[notice.Item] += notice.Count
		}
		task := cfg.Get("ComTask", int64(301+i))
		ok, err := e.Check(r, task["need_con"], Get(r, Key(26010, int64(301+i))))
		if err != nil || !ok {
			t.Fatal("backend milestone missing", i, err)
		}
	}
	if _, err = e.Bowl(r, "draw", id, 1); err == nil {
		t.Fatal("empty inventory draw accepted")
	}
	if Get(r, Key(13005, 130001)) != 0 || len(expected) == 0 {
		t.Fatal("draw consumption or rewards wrong")
	}
	for item, count := range expected {
		if Get(r, Key(13005, item)) != count {
			t.Fatal("draw notice differs from granted inventory", item)
		}
	}
	for _, task := range cfg.Tables["ComTask"] {
		if task.N("lib") == 104 && Get(r, Key(26010, task.N("tid"))) != 0 {
			t.Fatal("absolute milestone baselined")
		}
	}
	now = now.Add(24 * time.Hour)
	e.BowlDaily(r)
	if Get(r, 2132) != 0 || state(r)["bowl:draws"] != 40 {
		t.Fatal("daily reset changed weekly progress")
	}
	now = now.Add(7 * 24 * time.Hour)
	e.BowlDaily(r)
	if state(r)["bowl:draws"] != 0 {
		t.Fatal("weekly progress not reset")
	}
	if _, err = e.Bowl(r, "notice", id, 0); err == nil {
		t.Fatal("old season accepted")
	}
}
