package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRememberSeenAgesStopsUnlockReplay(t *testing.T) {
	r := &storage.Role{Attributes: map[string]any{}}
	rememberSeenAges(r)
	if Get(r, 9012) != 0 || Get(r, 7107) != 0 {
		t.Fatal("age 0 should not mark tech or mastery as seen")
	}
	r.Set(1007, 2)
	r.Set(9012, 5)
	rememberSeenAges(r)
	if Get(r, 9012) != 5 || Get(r, 7107) != 2 {
		t.Fatal("seen age moved backwards or mastery was not recorded", Get(r, 9012), Get(r, 7107))
	}
	r.Set(1007, 6)
	rememberSeenAges(r)
	if Get(r, 9012) != 6 || Get(r, 7107) != 6 {
		t.Fatal("current age was not recorded", Get(r, 9012), Get(r, 7107))
	}
}

func TestWalletWritesKeepCombatEffects(t *testing.T) {
	r := &storage.Role{Attributes: map[string]any{}, EffectMemo: map[string]any{"fx:companion": []effectHit{{Effect: 1}}}}
	r.Set(Key(13005, 100002), 10)
	if _, ok := loadEffectHits(r, "fx:companion"); !ok {
		t.Fatal("item grant dropped combat effect lists")
	}
	r.Set(Key(1012, 3), 1)
	if _, ok := loadEffectHits(r, "fx:companion"); ok {
		t.Fatal("tech unlock kept stale effect lists")
	}
}

func TestClockWritesKeepDerivedCombat(t *testing.T) {
	r := &storage.Role{Attributes: map[string]any{}, EffectMemo: map[string]any{"fx:prod": []effectHit{{Effect: 1}}}, DerivedStamp: 7}
	for _, id := range []int64{16012, 17012, 14076, 1131, 77041, Key(13005, 100000)} {
		r.Set(id, int64(99))
		if r.DerivedStamp != 7 {
			t.Fatal("clock cleared combat cache", id)
		}
		if _, ok := loadEffectHits(r, "fx:prod"); !ok {
			t.Fatal("clock dropped effect lists", id)
		}
	}
	r.Set(Key(2022, 1), 2)
	if r.DerivedStamp != 0 {
		t.Fatal("giant level kept a stale combat cache")
	}
	if _, ok := loadEffectHits(r, "fx:prod"); ok {
		t.Fatal("giant level kept stale effect lists")
	}
}

func TestUnchangedRoleSkipsSecondSync(t *testing.T) {
	r := &storage.Role{SyncValid: true}
	e := &Engine{Now: func() time.Time { return time.Unix(10, 0) }}
	r.SyncedSec = 10
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
}

func TestWalletTickUsesLightSync(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(100, 0) }}
	r := &storage.Role{Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	r.Set(Key(2004, 10), 1)
	r.Set(1030, 101)
	r.Set(5001, 1)
	stamp := roleDataStamp(r)
	r.DerivedStamp = stamp
	r.DerivedSec = 100
	r.UnlockSyncedSec = 100
	if err = e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if !r.SyncValid || r.UnlockSyncedSec != 100 || r.DerivedStamp != stamp {
		t.Fatal("light sync missed", r.SyncValid, r.UnlockSyncedSec, r.DerivedStamp)
	}
	r.Set(Key(13005, 100000), 7)
	if r.DerivedStamp != stamp {
		t.Fatal("wallet cleared combat cache")
	}
	if err = e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if !r.SyncValid || r.UnlockSyncedSec != 100 || r.DerivedStamp != stamp {
		t.Fatal("second wallet sync left light path", r.SyncValid, r.UnlockSyncedSec, r.DerivedStamp)
	}
}
