package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityConditionKeyFollowsStoredProgress(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1_700_000_000, 0) }}
	r := &storage.Role{ID: 7, Attributes: map[string]any{}}
	first := e.ActivityConditionKey(r)
	r.Set(1, 2)
	if e.ActivityConditionKey(r) == first {
		t.Fatal("attribute")
	}
	mid := e.ActivityConditionKey(r)
	if err := writePrivate(r, "activity:1", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if e.ActivityConditionKey(r) == mid {
		t.Fatal("record")
	}
	again := e.ActivityConditionKey(r)
	if err := writePrivate(r, "activity:1", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if e.ActivityConditionKey(r) != again {
		t.Fatal("same record")
	}
}
