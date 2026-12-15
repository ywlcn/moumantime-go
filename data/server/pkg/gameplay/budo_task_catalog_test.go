package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBudoTaskCatalogBattleClaims(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	world := &storage.Role{ID: 9000864, Account: "budo-task-world", Attributes: map[string]any{}}
	actor := teamPveTestRole(t, e, 7701, "budo-task-player")
	enemy := teamPveTestRole(t, e, 7702, "budo-task-enemy")
	for _, r := range []*storage.Role{actor, enemy} {
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(2004, 5070), 1)
		r.Set(1061, 1)
		if _, err := e.BudoLocal(world, r, "enter", gameconfig.Row{"activityId": BudoActivityID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ActivityClaim(actor, 864, []int64{16001}); !IsRefusal(err) {
		t.Fatal("unearned battle task", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := e.BudoLocal(world, actor, "battle", gameconfig.Row{"activityId": BudoActivityID, "targetId": enemy.ID, "costNum": 0}); err != nil {
			t.Fatal(err)
		}
	}
	progress, err := e.budoTaskValue(actor, "budo_daily", func() int64 { p, _, _ := e.activityPeriod(); return p }())
	if err != nil || progress != 3 {
		t.Fatal("real battle progress", progress, err)
	}
	before := Get(actor, Key(13005, 101000))
	if _, err = e.ActivityClaim(actor, 864, []int64{16001, 16002, 16003}); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) != before+20 {
		t.Fatal("battle tasks not granted")
	}
	raw, _ := json.Marshal(actor)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	actor = &restored
	if _, err = e.ActivityClaim(actor, 864, []int64{16001}); !IsRefusal(err) {
		t.Fatal("duplicate after reload", err)
	}
	if _, err = e.ActivityClaim(actor, 864, []int64{16004}); !IsRefusal(err) {
		t.Fatal("future battle tier", err)
	}
	d, err := e.ActivityDetail(actor, 864)
	if err != nil {
		t.Fatal(err)
	}
	rows := d.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["conditionConfig"].([]any)
	if len(rows) != 22 {
		t.Fatal("missing native task rows", len(rows))
	}
	found := false
	qualityBytes, err := os.ReadFile("../gameconfig/data/Quality.json")
	if err != nil {
		t.Fatal(err)
	}
	var quality []gameconfig.Row
	if err = json.Unmarshal(qualityBytes, &quality); err != nil {
		t.Fatal(err)
	}
	for _, q := range quality {
		if q.N("tid") == 3 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing native title quality")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.ActivityClaim(actor, 864, []int64{16001}); !IsRefusal(err) {
		t.Fatal("yesterday battle replay", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	p, _, _ := e.activityPeriod()
	if score, err := e.budoTaskValue(actor, "budo_score", p); err != nil || score != 0 {
		t.Fatal("stale season score", score, err)
	}
}
