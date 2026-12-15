package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestWarKillNoticeScopeShutdownAndBound(t *testing.T) {
	world := &storage.Role{Account: "world", ID: 1, Attributes: map[string]any{}}
	makeRole := func(acc string, id, guild int64) *storage.Role {
		r := &storage.Role{Account: acc, ID: id, Attributes: map[string]any{}}
		r.Set(63041, 2)
		r.Set(36041, 100)
		r.Set(71041, 2)
		r.Set(1052, guild)
		if err := writePrivate(r, "war:world-clock", WarWorldClock{World: "world", Opened: 1}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := makeRole("a", 2, 10), makeRole("b", 3, 20)
	for i := 0; i < 5; i++ {
		if err := warRecordPlayerVictory(world, a, b); err != nil {
			t.Fatal(err)
		}
	}
	cursor, _ := WarKillCursor(world)
	if err := warRecordPlayerVictory(world, b, a); err != nil {
		t.Fatal(err)
	}
	events, err := WarKillEventsAfter(world, cursor)
	if err != nil || len(events) != 1 || !events[0].Notice.ShutDown || events[0].Notice.Count != 5 || events[0].Notice.PlayerID != b.ID {
		t.Fatalf("shutdown %+v %v", events, err)
	}
	p := &WarKillPush{Account: a.Account, World: world.Account, Union: 10, Events: events}
	if code, _, err := p.Refresh(a); code != 80090112 || err != nil {
		t.Fatal(code, err)
	}
	for _, key := range []int64{63041, 36041, 71041, 1052} {
		old := Get(a, key)
		a.Set(key, old+1)
		if code, _, err := p.Refresh(a); code != 0 || err != nil {
			t.Fatalf("scope %d: %d %v", key, code, err)
		}
		a.Set(key, old)
	}
	if err := writePrivate(a, "war:world-clock", WarWorldClock{World: "different", Opened: 1}); err != nil {
		t.Fatal(err)
	}
	if code, _, err := p.Refresh(a); code != 0 || err != nil {
		t.Fatal(code, err)
	}
	b.Set(1052, 30)
	if err := warRecordPlayerVictory(world, b, a); err != nil {
		t.Fatal(err)
	}
	v, _ := warReadKillStreak(world.Account, b)
	if v.Count != 1 {
		t.Fatal("guild change retained streak", v)
	}
	for i := 0; i < 650; i++ {
		if err := warRecordPlayerVictory(world, b, a); err != nil {
			t.Fatal(err)
		}
	}
	all, err := WarKillEventsAfter(world, 0)
	if err != nil || len(all) != 128 {
		t.Fatal("unbounded history", len(all), err)
	}
	a.Set(63041, 3)
	b.Set(63041, 3)
	if err := warRecordPlayerVictory(world, b, a); err != nil {
		t.Fatal(err)
	}
	v, _ = warReadKillStreak(world.Account, b)
	if v.Count != 1 {
		t.Fatal("round retained streak", v)
	}
}
