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

func TestAssistantDevelopmentConcurrentAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			s, err = storage.OpenConfig(f)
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
	e := &gameplay.Engine{Config: cfg}
	ra := game.New(&message.Context{Store: a, Initialize: user.Initial, Engine: e}).Registry
	rb := game.New(&message.Context{Store: b, Initialize: user.Initial, Engine: e}).Registry
	account := fmt.Sprintf("assistant-dev-%d", time.Now().UnixNano())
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
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "assistant", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

	now := time.Now()
	e.Now = func() time.Time { return now }
	check("figureLevelUp", map[string]any{"tid": int64(166002)}, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 166002), 1) })
	concurrent := func(op string, data any) {
		t.Helper()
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
				out, err := call(reg, op, data)
				if err != nil {
					t.Error(err)
				}
				results <- err == nil && out.Response.Code == nil
			}(i)
		}
		wg.Wait()
		close(results)
		n := 0
		for success := range results {
			if success {
				n++
			}
		}
		if n != 1 {
			t.Fatal(op, "successful requests", n)
		}
	}
	concurrent("figureLevelUp", map[string]any{"tid": int64(166002)})
	if gameplay.Get(load(), gameplay.Key(8161, 166002)) != 1 || gameplay.Get(load(), gameplay.Key(13005, 166002)) != 0 {
		t.Fatal("figure double spend")
	}
	check("figureLevelUp", map[string]any{"tid": int64(166001)}, false)
	concurrent("startUseTry", nil)
	start := gameplay.Get(load(), gameplay.Key(6161, cfg.Constants.N("ASSISTANT_VERSION")))
	if start != now.Unix() || gameplay.Get(load(), 1025) != 0 {
		t.Fatal("trial activated paid entitlement")
	}
	now = now.Add(96 * time.Hour)
	check("startUseTry", nil, false)
	check("saveSwitchInfo", []any{map[string]any{"key": int64(5), "openFlag": true}, map[string]any{"key": int64(9999), "openFlag": false}}, false)
	if gameplay.Get(load(), gameplay.Key(3161, 5)) != 0 {
		t.Fatal("partial switches persisted")
	}
	check("saveSwitchInfo", []any{map[string]any{"key": int64(5), "openFlag": true}}, true)
	check("saveSwitchInfo", []any{map[string]any{"key": int64(24), "openFlag": true}}, false)
	check("saveSwitchInfo", []any{map[string]any{"key": int64(24), "openFlag": false}}, true)
	check("saveSwitchInfo", []any{map[string]any{"key": int64(5), "openFlag": true}, map[string]any{"key": int64(5), "openFlag": false}}, false)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(8161, 166002)) != 1 || gameplay.Get(saved, gameplay.Key(3161, 5)) != 1 || gameplay.Get(saved, gameplay.Key(6161, cfg.Constants.N("ASSISTANT_VERSION"))) != start {
		t.Fatal("assistant reopen", err)
	}
}
