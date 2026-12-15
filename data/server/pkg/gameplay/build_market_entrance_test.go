package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestMarketBuildingEntranceUnlockPersists(t *testing.T) {
	e := buildRemainingEngine(t)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func() *storage.Role { return buildRemainingRole() }
	for _, id := range []int64{601, 602, 608} {
		mapID := e.Config.Get("Build", id).N("map")
		_, err = s.Transaction("market-entry", init, func(r *storage.Role) error {
			r.Set(Key(14020, mapID), 1)
			r.Set(Key(6010, 32), 3)
			return e.UnlockBuild(r, id)
		})
		if !IsRefusal(err) {
			t.Fatalf("%d unlocked before event completion: %v", id, err)
		}
		_, err = s.Transaction("market-entry", init, func(r *storage.Role) error {
			r.Set(Key(6010, 32), 4)
			r.Set(Key(14020, mapID), 0)
			return e.UnlockBuild(r, id)
		})
		if !IsRefusal(err) {
			t.Fatalf("%d unlocked on locked map: %v", id, err)
		}
		_, err = s.Transaction("market-entry", init, func(r *storage.Role) error {
			r.Set(Key(14020, mapID), 1)
			r.Set(Key(6010, 32), 4)
			return e.UnlockBuild(r, id)
		})
		if err != nil {
			t.Fatalf("%d real condition: %v", id, err)
		}
		_, err = s.Transaction("market-entry", init, func(r *storage.Role) error { return e.UnlockBuild(r, id) })
		if err != nil {
			t.Fatalf("%d repeat: %v", id, err)
		}
	}
	r, err := s.LoadOrCreate("market-entry", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{601, 602, 608} {
		if Get(r, Key(3020, id)) != 1 || Get(r, Key(2020, id)) != 1 {
			t.Fatalf("%d not persisted", id)
		}
		if !IsRefusal(e.LevelBuild(r, id)) {
			t.Fatal("entrance acquired upgrade operation")
		}
	}
	if Get(r, Key(13005, 100001)) != 1000000 {
		t.Fatal("free entry changed inventory")
	}
}
