package gameplay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSeasonQueryActualActivities(t *testing.T) {
	e := teamPveTestEngine(t)
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := teamPveTestRole(t, e, 9123, "season-query")
	r.Set(Key(2004, 8021), 0)
	if _, er := e.SeasonQueryEnter(r, 858); !IsRefusal(er) {
		t.Fatal("locked season")
	}
	r.Set(5001, 29)
	if er := e.Sync(r); er != nil {
		t.Fatal(er)
	}
	if Get(r, Key(2004, 8021)) != 1 {
		t.Fatal("real age4 did not unlock8021")
	}
	r.Set(Key(2004, 1034), 1)
	r.Set(1061, 1)
	r.Set(Key(3325, 1), 123)
	before := Get(r, Key(13005, 101000))
	out, er := e.SeasonQueryEnter(r, 858)
	if er != nil {
		t.Fatal(er)
	}
	rows := out.(map[string]any)["openedActivities"].([]map[string]any)
	if len(rows) == 0 {
		t.Fatal("real current activities omitted")
	}
	found := false
	for _, v := range rows {
		if v["activityType"] == int64(147) {
			found = true
		}
		if v["endTime"].(int64) > now.Unix()+8*86400 {
			t.Fatal("endTime must seconds")
		}
	}
	if !found {
		t.Fatal("real published sixCamp missing")
	}
	if Get(r, 1325) != 1 || Get(r, 9325) != 858 || Get(r, Key(3325, 1)) != 123 || Get(r, Key(13005, 101000)) != before {
		t.Fatal("query fabricated or reset points/assets")
	}
	r.Set(1325, 2)
	e.SeasonQueryProject(r)
	if Get(r, 1325) != 2 {
		t.Fatal("existing valid season replaced")
	}
	detail, er := e.GenericActivityDetail(r, 858)
	if er != nil {
		t.Fatal(er)
	}
	if _, er = e.SeasonQueryEnter(r, 859); !IsRefusal(er) {
		t.Fatal("foreign activity")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"reply": out, "detail": detail, "season": Get(r, 1325), "activityId": Get(r, 9325)}, "", "  ")
		if er = os.WriteFile(filepath.Join(d, "season-wire.json"), raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(5 * 24 * time.Hour)
	ended, er := e.SeasonQueryEnter(r, 858)
	if er != nil {
		t.Fatal(er)
	}
	for _, v := range ended.(map[string]any)["openedActivities"].([]map[string]any) {
		if v["endTime"].(int64) <= now.Unix() {
			t.Fatal("expired activity listed")
		}
	}
}
