package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestWonderAppearanceOwnershipMapAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tables["Wonder"]) == 0 {
		t.Fatal("missing original wonders")
	}
	account := "wonder-appearance"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "wonder", Operation: "setUseWonder", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	data := func(id, m int64) any { return map[string]any{"wonderTid": id, "mapType": m} }
	set := func(key, value int64) {
		t.Helper()
		_, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(key, value); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	set(5001, 1)
	call(data(0, 1), false)
	set(5001, 14)
	set(gameplay.Key(14020, 1), 0)
	call(data(0, 1), false)
	set(gameplay.Key(14020, 1), 1)
	call(data(0, 1), true)
	var last int64
	for _, row := range cfg.Tables["Wonder"] {
		id := row.N("tid")
		call(data(id, 1), false)
		set(gameplay.Key(16095, id), 1)
		call(data(id, 1), true)
		last = id
	}
	for _, bad := range []any{nil, map[string]any{}, data(-1, 1), data(99999999, 1), data(0, -1), data(0, 99999999), map[string]any{"wonderTid": 0.5, "mapType": 1}, map[string]any{"wonderTid": 0, "mapType": 1, "unlock": true}} {
		call(bad, false)
	}
	for _, row := range cfg.Tables["MapType"] {
		if row.N("map_type") != 0 {
			set(gameplay.Key(14020, row.N("tid")), 1)
			call(data(0, row.N("tid")), false)
		}
	}
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(3095, 1)) != last {
		t.Fatal("appearance not persisted or invalid request mutated it")
	}
	if gameplay.Get(p, 6095) != gameplay.Get(r, 6095) || gameplay.Get(p, gameplay.Key(13005, 101000)) != gameplay.Get(r, gameplay.Key(13005, 101000)) {
		t.Fatal("appearance changed reward state")
	}
	call(data(0, 1), true)
	p, err = s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(3095, 1)) != 0 || gameplay.Get(p, gameplay.Key(16095, last)) != 1 {
		t.Fatal("default selection changed ownership")
	}
}
