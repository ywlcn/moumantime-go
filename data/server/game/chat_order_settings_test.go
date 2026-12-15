package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
	"testing"
)

func TestChatOrderStringKeysAtomicReorderAndReload(t *testing.T) {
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
	account := "chat-order-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	peers := []int64{}
	for i := 0; i < 3; i++ {
		a := "chat-order-peer-" + strconv.Itoa(i)
		p, err := s.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(p *storage.Role) error {
			p.Set(1061, gameplay.Get(r, 1061))
			if i == 2 {
				p.Set(1061, 999)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		peers = append(peers, p.ID)
	}
	key := func(id int64) string { return strconv.FormatInt(gameplay.Key(4148, id), 10) }
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data []any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	call([]any{key(peers[0]), 1}, true)
	call([]any{key(peers[1]), 2}, true)
	for _, data := range [][]any{{key(peers[0]), 2}, {key(peers[0]), 0}, {key(peers[1]), 100}, {key(peers[1]), true}, {key(peers[2]), 3}, {key(r.ID), 3}, {key(9000000000), 3}, {key(peers[0]), 1, "1093", 999}} {
		call(data, false)
	}
	// Whole-batch validation permits swapping and contiguous removal.
	call([]any{key(peers[0]), 2, key(peers[1]), 1}, true)
	call([]any{key(peers[1]), 0, key(peers[0]), 1}, true)
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(4148, peers[0])) != 1 || gameplay.Get(p, gameplay.Key(4148, peers[1])) != 0 {
		t.Fatal("chat order not durable")
	}
	if gameplay.Get(p, gameplay.Key(5148, peers[0])) != 0 || gameplay.Get(p, gameplay.Key(8148, peers[0])) != 0 {
		t.Fatal("order changed relationship or unread authority")
	}
	call([]any{key(peers[0]), 0}, true)
	call([]any{key(9000000000), 0}, true) // Removing an obsolete peer is harmless.
}
