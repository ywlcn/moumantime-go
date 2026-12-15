package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

// Export through the same main/detail dispatcher as login, including dynamic
// activities and dedicated implementations absent from generic catalog fixtures.
func TestBatch17AllOpenActivityShopWire(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 28, 4, 0, 0, 0, time.UTC) }}
	e.ClosedActivities = ProductionActivityClosures()
	r := &storage.Role{ID: 17001, Account: "batch17-catalog", Attributes: map[string]any{}}
	r.Set(1061, 1)
	for id := int64(1); id <= 12000; id++ {
		r.Set(Key(2004, id), true)
	}
	all := []any{}
	seen := map[int64]bool{}
	for _, raw := range e.ActivityMain(r) {
		main := raw.(map[string]any)
		id, _ := activityNumber(main["activityId"])
		if seen[id] {
			continue
		}
		seen[id] = true
		detail, er := e.ActivityDetail(r, id)
		if er != nil {
			t.Errorf("activity %d: %v", id, er)
			continue
		}
		all = append(all, detail)
	}
	if path := os.Getenv("BATCH17_SHOP_WIRE"); path != "" {
		b, er := json.Marshal(all)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
	t.Logf("open activity details: %d", len(all))
}
