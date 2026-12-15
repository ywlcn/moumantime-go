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

func TestPlatformPageReadAcknowledgement(t *testing.T) {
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
	account := "platform-page-read"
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
	for _, delta := range []int64{-300, 0, 300} {
		call([]any{"2102", now.Unix() + delta}, true)
	}
	for _, data := range []any{[]any{2102, 0}, []any{2102, now.Unix() - 301}, []any{2102, now.Unix() + 301}, []any{102102, now.Unix()}, []any{1102, now.Unix()}, []any{3102, now.Unix()}, []any{2102, now.Unix(), gameplay.Key(13005, 101000), 999999}} {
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
	if gameplay.Get(p, 2102) != now.Unix() {
		t.Fatal("page read time not durable")
	}
	for _, raw := range cfg.Constants.A("WECHAT_FOLLOW_ITEM") {
		key := gameplay.Key(13005, gameconfig.Number(raw))
		if gameplay.Get(p, key) != gameplay.Get(r, key) {
			t.Fatal("page read granted follow rewards")
		}
	}
}
