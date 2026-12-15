package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityTaskAuditNativePayload(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 91700, Account: "task-audit-17", Attributes: map[string]any{}}
	for _, d := range genericActivityDefinitions() {
		r.Set(Key(2004, d.Unlock), 1)
	}
	r.Set(1061, 1)
	output := map[int64]any{}
	openSpecial := map[int64]bool{805: true, 809: true, 813: true, 814: true, 815: true, 816: true, 817: true, 818: true, 859: true}
	for _, d := range genericActivityDefinitions() {
		if !d.Publish && !openSpecial[d.ID] {
			continue
		}
		detail, err := e.ActivityDetail(r, d.ID)
		if err != nil {
			t.Fatalf("published activity %d detail: %v", d.ID, err)
		}
		output[d.ID] = detail
	}
	if p := os.Getenv("TASK_AUDIT_FIXTURE"); p != "" {
		raw, err := json.MarshalIndent(output, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
