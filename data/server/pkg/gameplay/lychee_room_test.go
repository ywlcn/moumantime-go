package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLycheeRoomPermissionWindowAndMembership(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 11, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	actor := &storage.Role{ID: 1, Attributes: map[string]any{}}
	actor.Set(1061, 1)
	actor.Set(Key(2004, 6140), true)
	actor.Set(1052, 10)
	world, unions := &storage.Role{Attributes: map[string]any{}}, &storage.Role{Attributes: map[string]any{}}
	guild := &UnionData{ID: 10, Leader: 1, Created: now.Add(-30 * 24 * time.Hour).Unix(), Members: map[int64]UnionMember{1: {ID: 1, Job: 2, Joined: now.Add(-30 * 24 * time.Hour).Unix()}}}
	reg := &UnionRegistry{Guilds: map[int64]*UnionData{10: guild}}
	if err = writePrivate(unions, "unions", reg); err != nil {
		t.Fatal(err)
	}
	call := func(op string, args gameconfig.Row) error {
		_, er := e.LycheeRoom(world, unions, actor, []*storage.Role{actor}, op, args)
		return er
	}
	if err = call("selectLine", gameconfig.Row{"line": int64(1)}); !IsRefusal(err) {
		t.Fatal("nonofficer selected", err)
	}
	member := guild.Members[1]
	member.Job = 1
	guild.Members[1] = member
	writePrivate(unions, "unions", reg)
	if err = call("selectLine", gameconfig.Row{"line": int64(999)}); !IsRefusal(err) {
		t.Fatal("invalid route accepted")
	}
	now = now.Add(time.Hour)
	if err = call("selectLine", gameconfig.Row{"line": int64(1)}); !IsRefusal(err) {
		t.Fatal("exclusive window end accepted")
	}
	now = time.Date(2026, 10, 25, 12, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	if err = call("donate", gameconfig.Row{"type": int64(2), "count": int64(1)}); !IsRefusal(err) {
		t.Fatal("late donation accepted")
	}
	if err = call("enter", gameconfig.Row{}); err != nil {
		t.Fatal("real race unavailable", err)
	}
	now = now.Add(10 * time.Hour)
	if err = call("enter", gameconfig.Row{}); err != nil {
		t.Fatal("settled room unavailable", err)
	}
	delete(guild.Members, 1)
	writePrivate(unions, "unions", reg)
	if err = call("donateBaseData", gameconfig.Row{}); !IsRefusal(err) {
		t.Fatal("departed member accepted")
	}
}
