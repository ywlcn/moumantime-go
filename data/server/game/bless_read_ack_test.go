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

func TestBlessReadAcknowledgement(t *testing.T) {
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
	account := "bless-read"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v %v %v", data, out.Response.Code, err)
		}
	}
	call([]any{14067, now.Unix()}, false)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(2004, 961), 1)
		p.Set(5067, now.Unix()+3600)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []int64{now.Unix() - 300, now.Unix(), now.Unix() + 300} {
		call([]any{14067, v}, true)
	}
	for _, data := range []any{[]any{14067, 0}, []any{14067, now.Unix() - 301}, []any{14067, now.Unix() + 301}, []any{114067, now.Unix()}, []any{14067, now.Unix(), 5067, 9999999999}} {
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
	if gameplay.Get(p, 14067) != now.Unix() || gameplay.Get(p, 5067) != now.Unix()+3600 {
		t.Fatal("read changed blessing lifetime or did not persist")
	}
}
