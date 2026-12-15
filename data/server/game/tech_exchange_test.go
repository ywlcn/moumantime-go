package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestTechIdleExchangeConcurrentAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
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
	now := time.Unix(1800000000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	ra := game.New(&message.Context{Store: a, Initialize: user.Initial, Engine: e}).Registry
	rb := game.New(&message.Context{Store: b, Initialize: user.Initial, Engine: e}).Registry
	account := fmt.Sprintf("tech-idle-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	mutate := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := a.Transaction(account, initial, func(r *storage.Role) error { fn(r); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		r, err := a.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(reg *message.Registry, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "tech", Operation: "exchange", Data: data})
	}
	check := func(data any, success bool) {
		t.Helper()
		out, err := call(ra, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(data, out.Response.Code, err)
		}
	}
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 8), 1)
		r.Set(gameplay.Key(2004, 1021), 1)
		e.SyncTechExchange(r)
	})
	if gameplay.Get(load(), 16012) != 0 || gameplay.Get(load(), 17012) != now.Unix() {
		t.Fatal("migration credited historic time")
	}
	for _, data := range []any{[]any{}, map[string]any{"count": 100}, map[string]any{"time": 1}} {
		check(data, false)
	}
	now = now.Add(239 * time.Second)
	check(nil, false)
	now = now.Add(2 * time.Second)
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, err := call(reg, nil)
			if err != nil {
				t.Error(err)
			}
			results <- err == nil && out.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for ok := range results {
		if ok {
			success++
		}
	}
	if success != 1 || gameplay.Get(load(), 16012) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110008)) != 1 {
		t.Fatal("duplicate/lost idle award", success)
	}
	// Active research pauses even after its end until the client finishes it.
	mutate(func(r *storage.Role) { r.Set(3012, 103); r.Set(5012, now.Unix()+1) })
	now = now.Add(2 * time.Hour)
	check(nil, false)
	mutate(func(r *storage.Role) { e.SyncTechExchange(r); r.Set(3012, 0) })
	if gameplay.Get(load(), 16012) != 1 {
		t.Fatal("active research credited idle time")
	}
	now = now.Add(119 * time.Second)
	mutate(func(r *storage.Role) { r.Set(29063, 1) })
	check(map[string]any{}, true)
	if gameplay.Get(load(), 16012) != 0 || gameplay.Get(load(), gameplay.Key(13005, 110008)) != 2 {
		t.Fatal("forever rate incorrect")
	}
	// Overflow rolls back both the claim and its lazy time settlement.
	now = now.Add(10 * 24 * time.Hour)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110008), int64(9007199254740991)) })
	before := gameplay.Get(load(), 17012)
	check(nil, false)
	if gameplay.Get(load(), 16012) != 0 || gameplay.Get(load(), 17012) != before {
		t.Fatal("failed grant committed idle settlement")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110008), 2) })
	check(nil, true)
	want := int64(2) + cfg.Constants.N("TECH_EXCHANGE_MAX")/cfg.Constants.N("TECH_FOREVER_EXCHANGE")
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 110008)) != want || gameplay.Get(saved, 16012) != 0 {
		t.Fatal("cap/reopen mismatch", err)
	}
	watermark := now.Unix()
	now = now.Add(-time.Hour)
	check(nil, false)
	mutate(func(r *storage.Role) { e.SyncTechExchange(r) })
	if gameplay.Get(load(), 17012) != watermark {
		t.Fatal("clock rollback lowered watermark")
	}
}
