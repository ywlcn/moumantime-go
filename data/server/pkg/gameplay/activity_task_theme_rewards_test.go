package gameplay

import (
	"reflect"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityTaskThemeMixedResourceUnits(t *testing.T) {
	// Native Budo rows alternate currency and consumables. Unit conversion must
	// never carry over from a currency into the next item or signature resource.
	for _, test := range []struct {
		cid, tier int64
		want      map[int64]int64
	}{
		{16001, 0, map[int64]int64{112001: 1, 100000: 34069, 100001: 1000}},
		{16002, 0, map[int64]int64{100000: 33169, 110130: 2, 100001: 1000}},
		{16005, 0, map[int64]int64{100000: 34469, 110130: 3, 100001: 2000}},
		{16002, 2, map[int64]int64{100000: 35203, 110130: 4, 100001: 3000}},
	} {
		got := map[int64]int64{}
		for _, p := range activityTaskThemePrizes(864, test.cid, test.tier) {
			if _, exists := got[p.Item]; exists {
				t.Fatal("duplicate resource instead of merged supply", p.Item)
			}
			got[p.Item] = p.Count
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("condition %d tier %d: got %v want %v", test.cid, test.tier, got, test.want)
		}
	}
}

func TestActivityTaskThemeRewardsValidAndStable(t *testing.T) {
	e := ployTestEngine(t)
	for id, items := range activityTaskThemes.Activities {
		for _, item := range items {
			if e.Config.Get("Item", item) == nil {
				t.Fatalf("activity %d unknown theme item %d", id, item)
			}
			r := &storage.Role{ID: 900000 + id, Account: "theme", Attributes: map[string]any{}}
			if err := e.Grant(r, NewAward(), item, 1); err != nil {
				t.Errorf("activity %d theme item %d cannot grant: %v", id, item, err)
			}
		}
	}
	for _, base := range activityBase {
		themed := applyActivityTaskThemeRewards(base)
		if len(themed.Conditions) != len(base.Conditions) {
			t.Fatal("changed task identities")
		}
		for i, c := range base.Conditions {
			if themed.Conditions[i].ID != c.ID {
				t.Fatal("changed task id")
			}
			if len(c.Normal) > 0 && len(themed.Conditions[i].Normal) != len(c.Normal)+len(activityTaskThemePrizes(base.ID, c.ID, 0)) {
				t.Fatal("missing themed guaranteed slot", base.ID, c.ID)
			}
		}
	}
}

func TestActivityTaskThemeClaimMatchesWire(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 91701, Account: "theme-claim", Attributes: map[string]any{}}
	r.Set(Key(2004, 5033), 1)
	if err := e.VoyageBuildProject(r); err != nil {
		t.Fatal(err)
	}
	d, err := e.genericDefinition(r, 850)
	if err != nil {
		t.Fatal(err)
	}
	c, err := objective(d, 1)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[int64]int64{}
	for _, slot := range c.Normal {
		if len(slot) != 1 {
			t.Fatal("unexpected optional theme reward")
		}
		expected[slot[0].Item] += slot[0].Count
	}
	if _, err = e.GenericActivityClaim(r, 850, []int64{1}, false); err != nil {
		t.Fatal(err)
	}
	for item, count := range expected {
		if Get(r, Key(13005, item)) != count {
			t.Fatal("theme prize actual grant mismatch", item, count)
		}
	}
	if _, err = e.GenericActivityClaim(r, 850, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("theme reward duplicate", err)
	}
	for item, count := range expected {
		if Get(r, Key(13005, item)) != count {
			t.Fatal("duplicate modified theme prize", item)
		}
	}
}
