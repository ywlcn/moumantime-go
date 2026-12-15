package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestModPreviewRewardsAndPrerequisites(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if _, err = e.ModPreviewReward(r, 8); err == nil {
		t.Fatal("locked module rewarded")
	}
	r.Set(Key(2004, 970), 1)
	if _, err = e.ModPreviewReward(r, 970); err == nil {
		t.Fatal("preview claim prerequisite bypassed")
	}
	for _, id := range []int64{8, 10, 11, 118, 990, 970} {
		r.Set(Key(2004, id), 1)
		a, err := e.ModPreviewReward(r, id)
		if err != nil || len(a.IDs) != 1 {
			t.Fatal("reward unavailable", id, a, err)
		}
		if _, err = e.ModPreviewReward(r, id); err == nil {
			t.Fatal("duplicate reward accepted")
		}
	}
	if Get(r, Key(13005, 101000)) != 120 {
		t.Fatal("incorrect preview currency")
	}
	b, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ModPreviewReward(&restored, 8); err == nil {
		t.Fatal("claim lost after restart")
	}
}
