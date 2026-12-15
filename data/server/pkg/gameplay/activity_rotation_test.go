package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func rotationFixture(t *testing.T, rotate bool, now time.Time) (*Engine, *storage.Role) {
	t.Helper()
	e := ployTestEngine(t)
	e.ClosedActivities = ProductionActivityClosures()
	e.RotateActivities = rotate
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 10000000011, Account: "acc:rotation", Attributes: map[string]any{}}
	for _, d := range activityCatalog() {
		r.Set(Key(2004, d.Unlock), 1)
	}
	for _, mod := range []int64{8022, 8029, 5150, 5038, 1034, 975, 1005, 8008, 5065, 8019, 1003, freeAdUnlock(FreeAdGiftID), freeAdUnlock(FreeAdWatchID)} {
		if mod > 0 {
			r.Set(Key(2004, mod), 1)
		}
	}
	for _, id := range []int64{859, 860, 861} {
		p, _ := SixCampVariant(id)
		r.Set(Key(2004, p.Module), 1)
	}
	r.Set(1061, 1)
	return e, r
}

func activityMainID(row map[string]any) int64 {
	switch id := row["activityId"].(type) {
	case int64:
		return id
	case int:
		return int64(id)
	default:
		return 0
	}
}

func rotatingKeys(e *Engine, r *storage.Role) map[int64]bool {
	keys := map[int64]bool{}
	for _, raw := range e.ActivityMain(r) {
		id := activityMainID(raw.(map[string]any))
		key := activityRotationKey(id)
		if permanentFundIDs[id] || permanentFundIDs[key] {
			continue
		}
		keys[key] = true
	}
	return keys
}

func TestWeeklyActivityRotationCapsTen(t *testing.T) {
	now := time.Unix(1762000000, 0)
	e, r := rotationFixture(t, true, now)
	if n := len(activityRotationPool()); n <= weeklyOpenActivityCount {
		t.Fatalf("rotation pool %d is too small to rotate", n)
	}
	keys := rotatingKeys(e, r)
	if len(keys) == 0 || len(keys) > weeklyOpenActivityCount {
		t.Fatalf("open events %d, want 1..%d", len(keys), weeklyOpenActivityCount)
	}
	again := rotatingKeys(e, r)
	if len(again) != len(keys) {
		t.Fatal("same week changed the open set")
	}
	for key := range keys {
		if !again[key] {
			t.Fatal("same week changed the open set")
		}
	}
	var fund bool
	for _, raw := range e.ActivityMain(r) {
		row := raw.(map[string]any)
		id := activityMainID(row)
		if id == 801 {
			fund = true
		}
		if id == 812 || id == 859 || id == 860 || id == 861 {
			t.Fatalf("closed activity %d still listed", id)
		}
	}
	if !fund {
		t.Fatal("growth fund hidden")
	}
	open := e.weekRotation()
	var hidden int64
	for _, id := range activityRotationPool() {
		if id > 0 && !open[id] && !permanentFundIDs[id] {
			hidden = id
			break
		}
	}
	if hidden == 0 {
		t.Fatal("no activity left for next week")
	}
	if _, err := e.ActivityDetail(r, hidden); err == nil || !IsRefusal(err) {
		t.Fatalf("hidden activity %d still opens", hidden)
	}
	e.Now = func() time.Time { return now.Add(8 * 24 * time.Hour) }
	later := rotatingKeys(e, r)
	if len(later) == 0 || len(later) > weeklyOpenActivityCount {
		t.Fatalf("next week open events %d", len(later))
	}
	same := len(later) == len(keys)
	if same {
		for key := range keys {
			if !later[key] {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatal("next week kept the same activities")
	}
}

func TestActivityListStaysOpenWithoutRotation(t *testing.T) {
	e, r := rotationFixture(t, false, time.Unix(1762000000, 0))
	if n := len(rotatingKeys(e, r)); n <= weeklyOpenActivityCount {
		t.Fatalf("rotation flag leaked into unit engines, events %d", n)
	}
}
