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

func TestGiantChapterDerivedAcknowledgement(t *testing.T) {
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
	e := &gameplay.Engine{Config: cfg}
	account := "giant-chapter-derived"
	initial := func() *storage.Role { return user.Initial(account) }
	var chosen []int64
	want := map[int64]int64{}
	r, err := s.Transaction(account, initial, func(p *storage.Role) error {
		for _, g := range cfg.Tables["Giant"] {
			chapter := g.N("chapter")
			if want[chapter] >= 2 {
				continue
			}
			id := g.N("tid")
			want[chapter]++
			chosen = append(chosen, id)
			p.Set(gameplay.Key(1022, id), 1)
			p.Set(gameplay.Key(2022, id), 100)
			p.Set(gameplay.Key(13005, id), 99)
		}
		p.Set(gameplay.Key(20022, 1), 999)
		return e.Sync(p)
	})
	if err != nil {
		t.Fatal(err)
	}
	for chapter, count := range want {
		if gameplay.Get(r, gameplay.Key(20022, chapter)) != count {
			t.Fatal("stale count or copies/levels counted")
		}
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	call := func(data any, success bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("data=%v code=%v err=%v", data, out.Response.Code, err)
		}
	}
	call([]any{gameplay.Key(20022, 1), want[1]}, true)
	call([]any{gameplay.Key(20022, 1), 999}, false)
	call([]any{gameplay.Key(20022, 1), 0}, false)
	call([]any{int64(20022), int64(0)}, false)
	call([]any{gameplay.Key(20022, 999), int64(0)}, false)
	call([]any{gameplay.Key(20022, 1), want[1], int64(5001), int64(999)}, false)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(1022, chosen[0]), 0); return e.Sync(p) })
	if err != nil {
		t.Fatal(err)
	}
	chapter := cfg.Get("Giant", chosen[0]).N("chapter")
	want[chapter]--
	call([]any{gameplay.Key(20022, chapter), want[chapter] + 1}, false)
	call([]any{gameplay.Key(20022, chapter), want[chapter]}, true)
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(20022, chapter)) != want[chapter] || gameplay.Get(p, 5001) != 1 {
		t.Fatal("bad persisted derived state")
	}
}
