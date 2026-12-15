package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLaurelDailyTaskCatalogAuthoritativeDay(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 19, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 9993, Account: "laurel-task", Attributes: map[string]any{}}
	r.Set(Key(2004, 6151), 1)
	r.Set(1061, 1)
	r.Set(Key(13005, 110356), 100)
	w := &storage.Role{ID: 9999, Account: "laurel-task-world", Attributes: map[string]any{}}
	if _, _, _, err := e.LaurelCommand(w, r, "prayer", gameconfig.Row{"ten": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 868, []int64{40100}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 868, []int64{40200}); !IsRefusal(err) {
		t.Fatal("future day claim")
	}
	now = now.Add(24 * time.Hour)
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 868, []int64{40200}); !IsRefusal(err) {
		t.Fatal("yesterday prayer reused")
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 868, []int64{40100}); !IsRefusal(err) {
		t.Fatal("expired day claim")
	}
}
