package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWonderAchievementAndPopularity(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if _, err = e.WonderAchievementReward(r, 1); !IsRefusal(err) {
		t.Fatal("locked", err)
	}
	r.Set(Key(2004, 157), 1)
	r.Set(7095, 1)
	if err = e.WonderPopularityLevelUp(r); !IsRefusal(err) {
		t.Fatal("missing conditions", err)
	}
	r.Set(6095, 100)
	r.Set(Key(13005, 100000), 3000)
	if err = e.WonderPopularityLevelUp(r); err != nil || Get(r, 7095) != 2 || Get(r, 6095) != 100 || Get(r, Key(13005, 100000)) != 3000 {
		t.Fatal("condition only, not cost", err)
	}
	if err = e.WonderPopularityLevelUp(r); !IsRefusal(err) {
		t.Fatal("next conditions", err)
	}
	row := cfg.Get("WonderAchievement", 1)
	_, args := Args(row.A("need_con"))
	target := gameconfig.Number(args[0])
	r.Set(8095, target-1)
	if _, err = e.WonderAchievementReward(r, 1); !IsRefusal(err) {
		t.Fatal("below threshold", err)
	}
	r.Set(8095, target)
	before := Get(r, Key(13005, 100000))
	a, err := e.WonderAchievementReward(r, 1)
	if err != nil || len(a.IDs) != len(row.A("reward_item")) || Get(r, Key(9095, 1)) != 1 {
		t.Fatal("award", a, err)
	}
	if Get(r, Key(13005, 100000)) <= before {
		t.Fatal("asset not credited")
	}
	raw, _ := json.Marshal(r)
	var loaded storage.Role
	if err = json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if _, err = e.WonderAchievementReward(&loaded, 1); !IsRefusal(err) {
		t.Fatal("reload duplicate", err)
	}
	if _, err = e.WonderAchievementReward(&loaded, 999999); !IsRefusal(err) {
		t.Fatal("unknown", err)
	}
	maxLevel := int64(0)
	for _, lv := range cfg.Tables["WonderPopularityLv"] {
		maxLevel = max(maxLevel, lv.N("popularity_lv"))
	}
	loaded.Set(7095, maxLevel)
	if err = e.WonderPopularityLevelUp(&loaded); !IsRefusal(err) {
		t.Fatal("max", err)
	}
	for _, ar := range cfg.Tables["WonderAchievement"] {
		if gameconfig.Number(ar.A("need_con")[0]) != 47 {
			t.Fatal("unsupported achievement condition", ar)
		}
	}
}
