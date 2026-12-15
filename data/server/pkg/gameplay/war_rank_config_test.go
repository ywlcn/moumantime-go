package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWarRankConfigShapeReadOnly(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "rank-preview", Attributes: map[string]any{}}
	if _, err = e.WarRankConfig(r, 1); err == nil {
		t.Fatal("locked")
	}
	r.Set(Key(2004, 5006), true)
	before, _ := json.Marshal(r)
	for _, tier := range []int64{2, -1} {
		if _, err = e.WarRankConfig(r, tier); err == nil {
			t.Fatal("invalid tier")
		}
	}
	out, err := e.WarRankConfig(r, 1)
	if err != nil {
		t.Fatal(err)
	}
	current, err := e.WarRankConfig(r, 0)
	if err != nil || len(current.RankTidList) != 4 {
		t.Fatal("default current tier unavailable", err)
	}
	if len(out.RankTidList) != 4 || len(out.CenterAward) != 3 {
		t.Fatal("shape")
	}
	for i, tid := range out.RankTidList {
		rows := out.CfgList[i]
		if len(rows) != 3 {
			t.Fatal("bands")
		}
		for _, v := range rows {
			if len(v.Params) != 4 || v.Rewards[0].ID != 110365 || v.Rewards[0].Count <= 0 {
				t.Fatal("reward")
			}
			if tid != 2111 && len(v.MasterRewards) != 2 {
				t.Fatal("guild role rewards")
			}
		}
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("query changed role")
	}
}
