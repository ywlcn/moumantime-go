package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRecruitmentFollowsTheBestBarracksOfTheArm(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(3020, 201), 1)
	r.Set(Key(2020, 201), 1)
	r.Set(Key(2021, 1), 101)
	r.Set(24002, 1000000)
	r.Set(Key(13005, 100001), 1000000)
	r.Set(Key(13005, 100002), 1000000)
	if err = e.CombatDerived(r); err != nil {
		t.Fatal(err)
	}
	oldCap := e.campLimit(r, 201)
	if oldCap < 1 {
		t.Fatal("old barracks has no capacity")
	}
	r.Set(Key(1021, 1), oldCap)
	if err = e.SummonSoldier(r, 201, 1); err == nil || err.Error() != "recruitment capacity or population insufficient" {
		t.Fatal("full early barracks should still refuse", err)
	}
	r.Set(Key(3020, 206), 1)
	r.Set(Key(2020, 206), 40)
	later := e.campBase(r, 206)
	if later <= oldCap {
		t.Fatal("later barracks did not raise the arm cap", oldCap, later)
	}
	// Effect 4017 from each camp stacks. The arm cap is both barracks, not the larger one.
	shared := oldCap + later
	if e.campArmLimit(r, 1) != shared {
		t.Fatal("arm cap", e.campArmLimit(r, 1), shared)
	}
	if err = e.CombatDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(12020, 201)) != shared || Get(r, Key(12020, 206)) != shared || Get(r, Key(15021, 1)) != shared || Get(r, Key(13099, 1)) != shared {
		t.Fatal("stacked cap not published to both barracks", Get(r, Key(12020, 201)), Get(r, Key(12020, 206)))
	}
	if Get(r, 23002) != oldCap {
		t.Fatal("second barracks counted the same soldiers twice", Get(r, 23002), oldCap)
	}
	food := Get(r, Key(13005, 100001))
	if err = e.SummonSoldier(r, 201, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1021, 1)) != oldCap+1 || Get(r, Key(13005, 100001)) >= food {
		t.Fatal("recruitment on the early barracks did not use the later cap")
	}
	r.Set(Key(1021, 1), shared)
	food = Get(r, Key(13005, 100001))
	if err = e.SummonSoldier(r, 206, 1); err == nil || err.Error() != "recruitment capacity or population insufficient" {
		t.Fatal("stacked cap must still refuse", err)
	}
	if Get(r, Key(1021, 1)) != shared || Get(r, Key(13005, 100001)) != food {
		t.Fatal("refused recruitment changed the army or the stock")
	}
}

// A full early camp still accepts recruits once the next era's barracks is unlocked,
// even while the current soldier tier still belongs to the old building.
func TestNewEraBarracksAddsCapacityWhileSoldierStaysEarly(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(3020, 201), 1)
	r.Set(Key(2020, 201), 1)
	r.Set(Key(2021, 1), 101)
	r.Set(24002, 1000000)
	r.Set(Key(13005, 100001), 100000000)
	r.Set(Key(13005, 100002), 100000000)
	if err = e.CombatDerived(r); err != nil {
		t.Fatal(err)
	}
	oldCap := e.campArmLimit(r, 1)
	r.Set(Key(1021, 1), oldCap)
	if err = e.SummonSoldier(r, 201, 1); err == nil {
		t.Fatal("full early camp should refuse before the new barracks exists", err)
	}
	r.Set(Key(3020, 206), 1)
	r.Set(Key(2020, 206), 1)
	added := e.campBase(r, 206)
	if added < 1 || e.campArmLimit(r, 1) != oldCap+added {
		t.Fatal("level-1 new barracks did not add beds", oldCap, added, e.campArmLimit(r, 1))
	}
	if err = e.CombatDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13099, 1)) != oldCap+added || Get(r, Key(12020, 206)) != oldCap+added {
		t.Fatal("new barracks cap not published", Get(r, Key(13099, 1)), Get(r, Key(12020, 206)))
	}
	if err = e.SummonSoldier(r, 206, added); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1021, 1)) != oldCap+added || Get(r, Key(2021, 1)) != 101 {
		t.Fatal("recruit on the new barracks did not keep the early soldier", Get(r, Key(1021, 1)), Get(r, Key(2021, 1)))
	}
	if err = e.SummonSoldier(r, 206, 1); err == nil {
		t.Fatal("stacked cap was exceeded")
	}
}
