package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFourSeaGiftCatalogDailyResetAndRefusals(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 86601, Account: "four-sea-catalog", Attributes: map[string]any{}}
	r.Set(Key(2004, 2066), 1)
	args := map[string]any{"mallId": int64(101), "count": int64(1)}
	before, _ := json.Marshal(r)
	if _, err := e.GenericActivityCommand(r, 866, "buyMall", args); !IsRefusal(err) {
		t.Fatal("insufficient currency accepted", err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed purchase changed role")
	}
	r.Set(Key(13005, 101000), 100)
	if _, err := e.GenericActivityCommand(r, 866, "buyMall", args); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, 866, "buyMall", args); !IsRefusal(err) {
		t.Fatal("daily limit ignored", err)
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(&restored, 866, "buyMall", args); !IsRefusal(err) {
		t.Fatal("limit lost after reload", err)
	}
	now = now.Add(24 * time.Hour)
	if _, err := e.GenericActivityCommand(&restored, 866, "buyMall", args); err != nil {
		t.Fatal("daily reset", err)
	}
	if Get(&restored, Key(13005, 101000)) != 80 || Get(&restored, Key(13005, 125001)) != 4 || Get(&restored, Key(13005, 125007)) != 60 {
		t.Fatal("configured cost/rewards differ after reset")
	}
}
