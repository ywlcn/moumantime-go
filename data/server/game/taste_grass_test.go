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

func TestTasteGrassConcurrentRollbackAndResearch(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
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
	account := fmt.Sprintf("taste-grass-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "role", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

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
		n := 0
		for ok := range results {
			if ok {
				n++
			}
		}
		if n != want {
			t.Fatal(op, "success count", n, want)
		}
	}

	grain := gameplay.Key(13005, 110000)
	completion := []any{int64(3014), true}
	check("updateDt", completion, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(6010, 11), 2) })
	check("updateDt", []any{gameplay.Key(3014, 1), true}, false)
	check("updateDt", []any{int64(3014), false}, false)
	check("updateDt", []any{int64(3014), int64(2)}, false)
	// The second recognised field fails after the first field grants its reward.
	check("updateDt", []any{int64(3014), true, int64(2014), true}, false)
	if gameplay.Get(load(), 3014) != 0 || gameplay.Get(load(), grain) != 0 {
		t.Fatal("failed batch retained completion or grain")
	}
	concurrent("updateDt", completion, 8)
	if gameplay.Get(load(), 3014) != 1 || gameplay.Get(load(), grain) != 1 {
		t.Fatal("completion must grant exactly one rice item")
	}
	if value, err := e.Value(load(), []any{int64(145), []any{}}); err != nil || value != 1 {
		t.Fatalf("taste grass finish condition: %d %v", value, err)
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.MapState(r, 11, 3); err != nil {
			return err
		}
		r.Set(1007, 2)
		r.Set(gameplay.Key(1012, 203), 1)
		return e.Research(r, 205)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(load(), grain) != 0 || gameplay.Get(load(), 3012) != 205 {
		t.Fatal("planting research did not consume rice")
	}
	check("updateDt", completion, true)
	if gameplay.Get(load(), grain) != 0 {
		t.Fatal("replay replenished consumed grain")
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.FinishResearch(r); err == nil {
			return fmt.Errorf("research finished before its timer")
		}
		// Advance only this isolated test engine's clock.
		done := gameplay.Get(r, 5012)
		e.Now = func() time.Time { return time.Unix(done, 0) }
		return e.FinishResearch(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 3014) != 1 || gameplay.Get(saved, grain) != 0 || gameplay.Get(saved, gameplay.Key(1012, 205)) != 1 || gameplay.Get(saved, 3012) != 0 {
		t.Fatal("completion or researched planting lost after reopen")
	}
}
