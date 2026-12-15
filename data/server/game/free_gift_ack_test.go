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
	"time"
)

func TestFreeGiftAcknowledgementDoesNotExtendOrReward(t *testing.T) {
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
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := "free-gift-ack"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	call := func(data []any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	call([]any{11063, now.Unix()}, false)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(2004, 1054), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call([]any{12063, 1}, false)
	first := now.Unix()
	call([]any{11063, first + 300, 12063, true}, true)
	call([]any{12063, false}, true)
	now = now.Add(time.Hour)
	call([]any{11063, now.Unix()}, true)
	for _, data := range [][]any{{11063, 0}, {11063, now.Unix() - 301}, {11063, now.Unix() + 301}, {111063, now.Unix()}, {112063, 1}, {12063, 2}, {11063, now.Unix(), 15063, 99}} {
		call(data, false)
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
	if gameplay.Get(p, 11063) != first || gameplay.Get(p, 12063) != 0 || gameplay.Get(p, 15063) != 0 || gameplay.Get(p, gameplay.Key(13005, 101000)) != gameplay.Get(r, gameplay.Key(13005, 101000)) {
		t.Fatal("trigger changed expiry/reward or failed persistence")
	}
	now = now.Add(24 * time.Hour)
	call([]any{12063, 1}, false)
	call([]any{11063, now.Unix(), 12063, 1}, true)
	p, err = s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, 11063) != now.Unix() || gameplay.Get(p, 12063) != 1 {
		t.Fatal("new day did not trigger")
	}
}
