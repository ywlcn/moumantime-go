package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestAdventureRewardCatalogClaimsAndDailyReset(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 91004, Account: "adventure-rewards-fixture", Attributes: map[string]any{}}
	r.Set(Key(2004, 5037), true)
	r.Set(Key(2004, 5052), true)
	r.Set(1061, 1)
	r.Set(Key(13005, 101000), 100000)
	r.Set(Key(13005, 142102), 100)
	if _, err = e.GenericActivityClaim(r, 863, []int64{701}, false); !IsRefusal(err) {
		t.Fatal("unearned fund", err)
	}
	begin, _, _ := e.activityPeriod()
	if err = writePrivate(r, fiveHillLocalKey, FiveHillJourney{Begin: begin, Score: 300, Rolls: 10}); err != nil {
		t.Fatal(err)
	}
	r.Set(20154, 600)
	for _, id := range []int64{701, 801, 901} {
		if _, err = e.GenericActivityClaim(r, 863, []int64{id}, false); err != nil {
			t.Fatal(id, err)
		}
	}
	before := Get(r, Key(13005, 137014))
	if _, err = e.GenericActivityClaim(r, 863, []int64{701}, true); !IsRefusal(err) {
		t.Fatal("unbought tier", err)
	}
	for _, id := range []int64{863701, 863702} {
		if _, err = e.GenericActivityCommand(r, 863, "buyMall", map[string]any{"mallId": id, "count": int64(1)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = e.GenericActivityClaim(r, 863, []int64{701}, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 137014)) <= before {
		t.Fatal("paid rewards missing")
	}
	if _, err = e.GenericActivityClaim(r, 863, []int64{701}, true); !IsRefusal(err) {
		t.Fatal("duplicate paid claim", err)
	}
	if _, err = e.GenericActivityCommand(r, 863, "clienttrigger", map[string]any{"progress": int64(1)}); !IsRefusal(err) {
		t.Fatal("forged journey progress", err)
	}
	if _, err = e.TreasureHunting(r, "custom", map[string]int64{"stage": 1, "index": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.TreasureHunting(r, "fire", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 848, []int64{701}, false); err != nil {
		t.Fatal("daily fire", err)
	}
	if _, err = e.GenericActivityClaim(r, 848, []int64{701}, false); !IsRefusal(err) {
		t.Fatal("duplicate daily", err)
	}
	before = Get(r, Key(13005, 101000))
	if _, err = e.GenericActivityCommand(r, 848, "buyMall", map[string]any{"mallId": int64(848700), "count": int64(2)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != before-20 {
		t.Fatal("shop did not debit")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.GenericActivityClaim(r, 848, []int64{701}, false); !IsRefusal(err) {
		t.Fatal("yesterday progress reused", err)
	}
	if _, err = e.TreasureHunting(r, "fire", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 848, []int64{701}, false); err != nil {
		t.Fatal("new day claim", err)
	}
	// Kyoto's task tab is distinct from its preserved lifetime achievements.
	kyotoDef := activityDefinitionByID(845)
	r.Set(Key(2004, kyotoDef.Unlock), true)
	if _, err = e.Kyoto(r, "chooseReward", 1, 0, "101=1#102=2#103=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Kyoto(r, "shoot", 1, 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 845, []int64{700}, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 845, []int64{700}, false); !IsRefusal(err) {
		t.Fatal("kyoto duplicate", err)
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.GenericActivityClaim(r, 845, []int64{700}, false); !IsRefusal(err) {
		t.Fatal("kyoto stale daily", err)
	}
	if _, err = e.Kyoto(r, "shoot", 1, 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 845, []int64{700}, false); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(2004, 3005), true)
	ls, err := e.lionState(r)
	if err != nil {
		t.Fatal(err)
	}
	ls.First, ls.Choice, ls.Last = true, 0, 0
	if err = e.saveLion(r, ls); err != nil {
		t.Fatal(err)
	}
	world := &storage.Role{ID: 91005, Account: "adventure-lion-world", Attributes: map[string]any{}}
	if _, err = e.LionTreasure(world, r, "draw", 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 844, []int64{700}, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 844, []int64{700}, false); !IsRefusal(err) {
		t.Fatal("lion duplicate", err)
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.GenericActivityClaim(r, 844, []int64{700}, false); !IsRefusal(err) {
		t.Fatal("lion stale daily", err)
	}
	if _, err = e.LionTreasure(world, r, "draw", 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 844, []int64{700}, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	p, err := e.activityProgress(r, 863)
	if err != nil {
		t.Fatal(err)
	}
	if p.Progress[701] != 0 || p.Progress[801] != 0 || p.Progress[901] != 0 || p.Tiers[1] {
		t.Fatal("stale five hill period", p)
	}
}
