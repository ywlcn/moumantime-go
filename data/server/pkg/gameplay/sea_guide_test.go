package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestSeaGuideBattleAndOnceReward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 42, Attributes: map[string]any{}}
	if _, err = e.SeaGuideFight(r); !IsRefusal(err) {
		t.Fatal("locked", err)
	}
	r.Set(Key(2004, 6141), 1)
	if _, err = e.SeaGuideFight(r); !IsRefusal(err) {
		t.Fatal("empty formation", err)
	}
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(1022, 102001), 1)
	r.Set(5001, 29)
	// Overwhelming robot fixture proves losses do not silently complete/award.
	original := cfg.Tables["ClimbRank"][0]["power"]
	cfg.Tables["ClimbRank"][0]["power"] = int64(1000000000000)
	out, err := e.SeaGuideFight(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["fightResult"].(battle.Result).Win || Get(r, 6309) != 0 || len(out.(map[string]any)["awardData"].(*Award).IDs) != 0 {
		t.Fatal("loss awarded")
	}
	cfg.Tables["ClimbRank"][0]["power"] = original
	r.Set(Key(10022, 102001), 1000000000)
	r.Set(Key(11022, 102001), 1000000000)
	out, err = e.SeaGuideFight(r)
	if err != nil {
		t.Fatal(err)
	}
	result := out.(map[string]any)["fightResult"].(battle.Result)
	if !result.Win || result.Report == "" || Get(r, 6309) != 1 {
		t.Fatal("battle outcome", result.Win)
	}
	for id, n := range map[int64]int64{101000: 10, 110121: 50, 110065: 8, 110022: 90} {
		if Get(r, Key(13005, id)) != n {
			t.Fatalf("award %d", id)
		}
	}
	if Get(r, 2309) != 0 || Get(r, 1036) != 0 || Get(r, 10036) != 0 {
		t.Fatal("tutorial changed daily/ladder state")
	}
	data, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaGuideFight(&restored); !IsRefusal(err) {
		t.Fatal("duplicate after reload", err)
	}
}
