package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestHorseTaskCatalogClaimsAndReset(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 9992, Account: "horse-task", Attributes: map[string]any{}}
	r.Set(Key(2004, 8008), 1)
	id, _, _ := e.horseActivityWeek()
	if err := e.HorseActivityDaily(r); err != nil {
		t.Fatal(err)
	}
	detail, err := e.HorseActivityDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	dm := detail.(map[string]any)
	cfg := dm["detailConfig"].(map[string]any)
	oldHash := cfg["md5"]
	cfg["commonConfig"].(map[string]any)["paramConfig"] = []any{map[string]any{"param": "HASH_REGRESSION", "value": "changed"}}
	if _, err = e.DecorateHorseTasks(r, dm); err != nil {
		t.Fatal(err)
	}
	if cfg["md5"] == oldHash {
		t.Fatal("horse static parameter change not hashed")
	}
	if _, err := e.HorseTaskClaim(r, id, []int64{35101}, false); !IsRefusal(err) {
		t.Fatal("unearned score")
	}
	state(r)["horse:activity-score"] = 60
	r.Set(Key(13005, 101000), 2000)
	if _, err := e.ActivityClaim(r, id, []int64{35101}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, id, "getBattlePassRewards", map[string]any{"idList": []any{int64(35201)}}); err != nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, 101000))
	if before != 2010 {
		t.Fatal("free fund reward", before)
	}
	if _, err := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, 15302) != 1 || Get(r, 16302) != 0 {
		t.Fatal("entitlement projection")
	}
	if _, err := e.GenericActivityCommand(r, id, "getBattlePassRewards", map[string]any{"idList": []any{int64(35201)}}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != before-300+30 {
		t.Fatal("paid free layer duplicated")
	}
	raw, _ := json.Marshal(r)
	r = &storage.Role{}
	if err := json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); !IsRefusal(err) {
		t.Fatal("duplicate fund purchase")
	}
	if _, err := e.GenericActivityCommand(r, id, "getBattlePassRewards", map[string]any{"idList": []any{int64(35201)}}); !IsRefusal(err) {
		t.Fatal("duplicate fund reward")
	}
	if _, err := e.GenericActivityCommand(r, id, "getFundsAward", nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, err := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": int64(101), "count": int64(1)})
		if i == 0 && err != nil || i == 1 && !IsRefusal(err) {
			t.Fatal("free daily limit", err)
		}
	}
	if path := os.Getenv("HORSE_TASK_FIXTURE"); path != "" {
		d, err := e.HorseActivityDetail(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.MarshalIndent(d, "", "  ")
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(24 * time.Hour)
	if _, err := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": int64(101), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if err := e.HorseActivityDaily(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 15302) != 0 || Get(r, 16302) != 0 {
		t.Fatal("old week entitlement")
	}
	if _, err := e.HorseTaskClaim(r, id, []int64{35102}, false); !IsRefusal(err) {
		t.Fatal("stale id accepted")
	}
}
