package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestProductionActivityClosurePreservesOtherSixCamp(t *testing.T) {
	e := ployTestEngine(t)
	e.ClosedActivities = ProductionActivityClosures()
	r := &storage.Role{ID: 71, Account: "closure-fixture", Attributes: map[string]any{}}
	r.Set(Key(2004, 1034), 1)
	for _, id := range []int64{859, 860, 861} {
		p, _ := SixCampVariant(id)
		r.Set(Key(2004, p.Module), 1)
	}
	found := map[int64]bool{}
	for _, raw := range e.ActivityMain(r) {
		found[raw.(map[string]any)["activityId"].(int64)] = true
	}
	for _, id := range []int64{812, 859, 860, 861} {
		if found[id] {
			t.Fatalf("closed activity %d published", id)
		}
		if _, err := e.ActivityDetail(r, id); err == nil || !IsRefusal(err) {
			t.Fatalf("closed detail %d accepted", id)
		}
	}
	if !found[815] {
		t.Fatal("unrequested peak closure")
	}
	other := ProductionActivityClosures()
	delete(other, 812)
	if !e.ActivityClosed(812) {
		t.Fatal("closure maps shared")
	}
}
