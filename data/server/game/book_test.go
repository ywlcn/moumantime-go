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

func TestBookProtocolConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("books-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "book", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

	check("active", map[string]any{"tid": int64(148100)}, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2004, 5900), 1); r.Set(gameplay.Key(13005, 149100), 100) })
	concurrent := func(op string, data any, want int) {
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
		success := 0
		for ok := range results {
			if ok {
				success++
			}
		}
		if success != want {
			t.Fatal(op, "concurrent successes", success, want)
		}
	}
	concurrent("active", map[string]any{"tid": int64(148100)}, 1)
	if gameplay.Get(load(), gameplay.Key(13005, 149100)) != 50 {
		t.Fatal("activation double charged")
	}
	check("levelUp", map[string]any{"tid": int64(148100), "count": int64(1), "free": true}, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110320), 40) })
	check("levelUp", map[string]any{"tid": int64(148100), "count": int64(2)}, false)
	if gameplay.Get(load(), gameplay.Key(5163, 148100)) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110320)) != 40 {
		t.Fatal("partial batch charged")
	}
	concurrent("levelUp", map[string]any{"tid": int64(148100), "count": int64(1)}, 1)
	concurrent("starUp", map[string]any{"tid": int64(148100)}, 1)
	if gameplay.Get(load(), gameplay.Key(6163, 148100)) != 1 || gameplay.Get(load(), gameplay.Key(13005, 149100)) != 0 {
		t.Fatal("star cost mismatch")
	}
	mutate(func(r *storage.Role) {
		for i, row := range cfg.Tables["Tech"] {
			if i >= 5 {
				break
			}
			r.Set(gameplay.Key(1012, row.N("tid")), 1)
		}
	})
	check("conAdd", map[string]any{"tidList": []any{int64(148100), int64(999999)}}, false)
	if gameplay.Get(load(), gameplay.Key(4163, 148100)) != 0 {
		t.Fatal("partial progress")
	}
	concurrent("conAdd", map[string]any{"tidList": []any{int64(148100)}}, 8)
	mutate(func(r *storage.Role) {
		for _, raw := range cfg.Get("BookSuit", 1).A("books") {
			id := gameconfig.Number(raw)
			r.Set(gameplay.Key(5163, id), 1)
			r.Set(gameplay.Key(6163, id), 1)
		}
	})
	concurrent("suitLevelUp", map[string]any{"tid": int64(1)}, 1)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(4163, 148100)) != 5 || gameplay.Get(saved, gameplay.Key(7163, 1)) != 1 || gameplay.Get(saved, gameplay.Key(13005, 110320)) != 0 {
		t.Fatal("book reopen mismatch", err)
	}
	// Deterministic reward fixture is process-local and never edits cfg556.
	pack := cfg.Get("AwardPack", 241034)
	originalList := pack["list"]
	pack["list"] = []any{int64(2523)}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110319), 1) })
	concurrent("draw", map[string]any{"chapter": int64(1), "count": int64(1), "useItem": int64(110319)}, 1)
	if gameplay.Get(load(), gameplay.Key(13005, 149100)) != 5 {
		t.Fatal("book piece reward missing")
	}
	concurrent("draw", map[string]any{"chapter": int64(1), "count": int64(1)}, 2)
	check("draw", map[string]any{"chapter": int64(1), "count": int64(10)}, false)
	check("draw", map[string]any{"chapter": int64(1), "count": int64(1), "useItem": int64(110320)}, false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(13005, 110319), 10)
		r.Set(gameplay.Key(13005, 149100), int64(9007199254740991))
	})
	check("draw", map[string]any{"chapter": int64(1), "count": int64(10), "useItem": int64(110319)}, false)
	if gameplay.Get(load(), gameplay.Key(13005, 110319)) != 10 || gameplay.Get(load(), gameplay.Key(1163, 1)) != 3 {
		t.Fatal("failed draw charged/incremented")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 149100), 0); r.Set(gameplay.Key(6163, 148100), 10) })
	check("draw", map[string]any{"chapter": int64(1), "count": int64(10), "useItem": int64(110319)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 110324)) != 50 || gameplay.Get(load(), gameplay.Key(13005, 149100)) != 0 {
		t.Fatal("max-star conversion missing")
	}
	pack["list"] = originalList
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(1163, 1), 299); r.Set(gameplay.Key(13005, 110319), 1) })
	out, err := call(ra, "draw", map[string]any{"chapter": int64(1), "count": int64(1), "useItem": int64(110319)})
	if err != nil || out.Response.Code != nil {
		t.Fatal("guarantee", out.Response.Code, err)
	}
	data := out.Response.Data.(map[string]any)
	bid := data["params"].([]int64)[0]
	if cfg.Get("Item", bid).N("quality") != 5 || data["counts"].([]int64)[0] != cfg.Get("Book", bid).N("piece_count") {
		t.Fatal("wrong guarantee reward", data)
	}
	now := time.Now()
	e.Now = func() time.Time { return now.Add(24 * time.Hour) }
	concurrent("draw", map[string]any{"chapter": int64(1), "count": int64(1), "useItem": nil}, 2)
	d := open()
	defer d.Close()
	saved, err = d.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(1163, 1)) != 302 || gameplay.Get(saved, gameplay.Key(2163, 1)) != 2 || gameplay.Get(saved, gameplay.Key(12163, 1)) != 2 {
		t.Fatal("daily draw reopen", err)
	}
}
