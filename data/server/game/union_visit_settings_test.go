package game_test

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestUnionVisitSettingsAtomicConcurrentAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, err = storage.OpenConfig(config)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("union-visit-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 10, 23, 6, 0, 0, 123000000, time.UTC)
	stamp := clock.UnixMilli()
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return clock }}
	makeRegistry := func(s *storage.Store) *message.Registry {
		return game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: engine}).Registry
	}
	regs := []*message.Registry{makeRegistry(a), makeRegistry(b)}
	call := func(reg *message.Registry, data []any) bool {
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 73, Module: "role", Operation: "updateDt", Data: data})
		return err == nil && out.Response.Code == nil
	}
	view := gameplay.Key(47051, 12345)
	coins := gameplay.Get(r, gameplay.Key(13005, 101000))
	if !call(regs[0], []any{int64(45051), stamp + 100, view, stamp - 100}) {
		t.Fatal("native millisecond view markers refused")
	}
	clock = clock.Add(time.Second)
	stamp2 := clock.UnixMilli()
	for _, bad := range [][]any{
		{int64(45051), stamp2, int64(47051), stamp2},
		{view, stamp2, gameplay.Key(45051, 1), stamp2},
		{int64(45051), stamp2, view, stamp2 + 300001},
		{int64(45051), stamp2, view, stamp2 - 300001},
		{int64(45051), stamp2, view, clock.Unix()},
		{int64(45051), stamp2, view, true},
		{int64(45051), stamp2, view, 1.5},
		{int64(45051), stamp2, int64(41051), int64(100)},
	} {
		if call(regs[0], bad) {
			t.Fatalf("invalid batch accepted: %v", bad)
		}
		got, err := b.LoadOrCreate(account, initial)
		if err != nil || gameplay.Get(got, 45051) != stamp || gameplay.Get(got, view) != stamp {
			t.Fatal("failed batch partially persisted", err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results <- call(regs[i%2], []any{int64(45051), stamp2, view, stamp2}) }(i)
	}
	wg.Wait()
	close(results)
	for ok := range results {
		if !ok {
			t.Fatal("concurrent acknowledgement failed")
		}
	}
	clock = clock.Add(-time.Second)
	if !call(regs[0], []any{int64(45051), stamp, view, stamp}) {
		t.Fatal("older acknowledgement refused")
	}
	c := open()
	defer c.Close()
	got, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(got, 45051) != stamp2 || gameplay.Get(got, view) != stamp2 {
		t.Fatal("reopen lost monotonic server timestamps")
	}
	if gameplay.Get(got, gameplay.Key(13005, 101000)) != coins || gameplay.Get(got, 41051) != 0 || gameplay.Get(got, gameplay.Key(44051, 1)) != 0 {
		t.Fatal("read marker changed rewards or honor")
	}
}
