package progression

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
)

func TestMajorRelationsSeatCacheWithoutLoad(t *testing.T) {
	f := relationsFixture(t)
	read := func(want int64) {
		t.Helper()
		store := f.b
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			var err error
			store, err = storage.OpenConfig(p)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
		}
		w, err := store.LoadOrCreate(f.world, func() *storage.Role { t.Fatal("world missing"); return nil })
		if err != nil {
			t.Fatal(err)
		}
		var world gameplay.MajorWorld
		if err = json.Unmarshal(w.Data[gameplay.MajorPowersWorldKey], &world); err != nil {
			t.Fatal(err)
		}
		b := world.Servers[1]
		if b.Seats[0].Slave != want {
			t.Fatalf("persisted seat count=%d want=%d without load", b.Seats[0].Slave, want)
		}
		for _, s := range b.Seats[1:] {
			if s.Slave != 0 {
				t.Fatal("empty seat count", s)
			}
		}
		count := int64(0)
		for _, v := range b.Relations.Links {
			if v.Master == f.actors[0].ID {
				count++
			}
		}
		if count != want {
			t.Fatal("canonical/cache mismatch")
		}
	}
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.rb, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	read(1)
	majorOK(t, f.call(f.rb, 1, "releaseSlave", map[string]any{"slave": nil}))
	read(0)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.rb, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	read(1)
	majorOK(t, f.call(f.ra, 0, "releaseSlave", map[string]any{"slave": f.actors[1].ID}))
	read(0)
}
