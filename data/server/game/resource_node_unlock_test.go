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

func TestResourceNodeUnlockGatesAndReload(t *testing.T) {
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
	account := "resource-node-unlock"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(id int64, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "build", Operation: "buildUnlock", Data: map[string]any{"buildTid": id}})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%d: %v %v", id, out.Response.Code, err)
		}
	}
	for _, id := range []int64{103, 104, 105} {
		_, args := gameplay.Args(cfg.Get("Build", id)["unlock_con"])
		tech := gameconfig.Number(args[0])
		_, err = s.Transaction(account, initial, func(p *storage.Role) error {
			p.Set(gameplay.Key(14020, 1), 0)
			p.Set(gameplay.Key(1012, tech), 1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		call(id, false)
		_, err = s.Transaction(account, initial, func(p *storage.Role) error {
			p.Set(gameplay.Key(14020, 1), 1)
			p.Set(gameplay.Key(1012, tech), 0)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		call(id, false)
		_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(1012, tech), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		call(id, true)
		call(id, true)
	}
	call(603, false)
	for _, id := range []int64{501, 502, 503} {
		mapID := cfg.Get("Build", id).N("map")
		_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(14020, mapID), 0); return nil })
		if err != nil {
			t.Fatal(err)
		}
		call(id, false)
		_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(14020, mapID), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		call(id, true)
		call(id, true)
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
	for _, id := range []int64{103, 104, 105, 501, 502, 503} {
		if gameplay.Get(p, gameplay.Key(3020, id)) != 1 || gameplay.Get(p, gameplay.Key(2020, id)) != 1 {
			t.Fatal("unlock did not persist")
		}
	}
}
