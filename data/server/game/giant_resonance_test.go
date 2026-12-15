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

func TestGiantResonanceProtocolConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("resonance-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "giantResonance", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}
	check("getGiantStarExp", map[string]any{"tid": int64(102001)}, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2004, 156), 1); r.Set(gameplay.Key(1022, 102001), 1) })
	check("batchGetGiantStarExp", map[string]any{"tidList": []any{int64(102001), int64(999999)}}, false)
	if gameplay.Get(load(), gameplay.Key(3094, 102001)) != 0 {
		t.Fatal("partial batch committed")
	}
	check("getGiantStarExp", map[string]any{"tid": int64(102001)}, true)
	check("getGiantStarExp", map[string]any{"tid": int64(102001)}, true)
	if gameplay.Get(load(), 1094) != 1 {
		t.Fatal("experience replay changed level")
	}
	check("getLevelReward", map[string]any{"level": 100}, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110130), int64(9007199254740991)) })
	before := gameplay.Get(load(), gameplay.Key(13005, 101000))
	check("getLevelReward", nil, false)
	if gameplay.Get(load(), 2094) != 0 || gameplay.Get(load(), gameplay.Key(13005, 101000)) != before {
		t.Fatal("partial level reward persisted")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110130), 0) })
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
			out, err := call(reg, "getLevelReward", nil)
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
	if success != 1 {
		t.Fatal("reward duplicated", success)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, 2094) != 1 || gameplay.Get(saved, gameplay.Key(13005, 110130)) != 1 || gameplay.Get(saved, gameplay.Key(13005, 101000)) != before+20 {
		t.Fatal("reward reopen mismatch", err)
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(8022, 102001), 3) })
	check("batchGetGiantStarExp", map[string]any{"tidList": []any{int64(102001)}}, true)
	if gameplay.Get(load(), 1094) != 3 || gameplay.Get(load(), 2094) != 1 {
		t.Fatal("new star claim/reward boundary mismatch")
	}
}
