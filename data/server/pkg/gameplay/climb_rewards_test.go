package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestClimbAchievementAndPeriodSettlement(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(10*86400-28800, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 114), 1)
	if _, err = e.ClimbAchievement(r, 350); err == nil {
		t.Fatal("unranked achievement accepted")
	}
	r.Set(3036, 1)
	a, err := e.ClimbAchievement(r, 350)
	if err != nil || len(a.IDs) == 0 {
		t.Fatal("achievement missing", err)
	}
	if _, err = e.ClimbAchievement(r, 350); err == nil {
		t.Fatal("achievement repeated")
	}
	for _, kind := range []int64{0, 1} {
		v, err := e.ClimbRewardList(r, kind)
		if err != nil || len(v.(map[string]any)["rewardList"].([]any)) == 0 {
			t.Fatal("preview empty", err)
		}
	}
	if err = e.ClimbDaily(r); err != nil {
		t.Fatal(err)
	}
	r.Set(1036, 1)
	state(r)["climb:participated:day"] = 1
	state(r)["climb:participated:week"] = 1
	before := Get(r, Key(13005, 110134))
	now = now.Add(24 * time.Hour) // day 11 is Monday: daily and weekly both settle.
	if err = e.ClimbDaily(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110134))-before != 60 {
		t.Fatal("rank-one daily/weekly reward wrong")
	}
	raw, _ := json.Marshal(r)
	r = &storage.Role{}
	if err = json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	if err = e.ClimbDaily(r); err != nil {
		t.Fatal(err)
	}
	now = now.Add(50 * 24 * time.Hour)
	if err = e.ClimbDaily(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110134))-before != 60 {
		t.Fatal("replay or offline reward duplicated")
	}
}

func TestLegacyCarUpgradeBoundaries(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 164), 1)
	r.Set(4098, 1)
	r.Set(Key(13005, 116001), 10000)
	r.Set(Key(13005, 116002), 10000)
	if err = e.Car(r, "carBaseStarUp", 0); err == nil {
		t.Fatal("early star upgrade accepted")
	}
	if err = e.Car(r, "carBaseAddExp", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4098) != 2 || Get(r, 7098) != 1 {
		t.Fatal("legacy upgrade state missing")
	}
	for e.Config.Get("CarStarLevel", e.carLevel(r).N("tid")+1).N("star") == 0 {
		if err = e.Car(r, "carBaseAddExp", 0); err != nil {
			t.Fatal(err)
		}
	}
	before := Get(r, Key(13005, 116001))
	if err = e.Car(r, "carBaseAddExp", 0); err == nil {
		t.Fatal("level upgrade crossed star")
	}
	if Get(r, Key(13005, 116001)) != before {
		t.Fatal("refusal charged")
	}
	if err = e.Car(r, "carBaseStarUp", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3098) != 1 || Get(r, 4098) != 1 {
		t.Fatal("star state wrong")
	}
}
