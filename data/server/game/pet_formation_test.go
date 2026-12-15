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

func TestPetFormationConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("pet-formation-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "pet", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}
	tid := func(id int64) any { return map[string]any{"tid": id} }
	link := func(id, slot int64) any { return map[string]any{"tid": id, "slot": slot} }
	mutate(func(r *storage.Role) {
		for _, mod := range []int64{970, 971, 977} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		r.Set(gameplay.Key(1071, 115018), 1)
		r.Set(gameplay.Key(2071, 115018), 1)
	})
	check("link", link(115001, 1), false)
	check("link", link(115018, 3), false)
	check("link", link(115018, 1), true)
	cost, err := e.CurveValue(cfg.Get("Pet", 115018).N("rise_cost"), 1)
	if err != nil {
		t.Fatal(err)
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110232), cost) })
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
	concurrent("rise", tid(1150181), 1)
	if gameplay.Get(load(), gameplay.Key(32071, 1150181)) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110232)) != 0 {
		t.Fatal("rise double spend")
	}
	check("evolve", tid(115018), false)
	mutate(func(r *storage.Role) {
		for part := int64(1); part <= 4; part++ {
			r.Set(gameplay.Key(32071, 1150180+part), 6)
		}
		r.Set(gameplay.Key(13005, 110232), 50)
	})
	concurrent("evolve", tid(115018), 1)
	if gameplay.Get(load(), gameplay.Key(33071, 115018)) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110232)) != 0 {
		t.Fatal("evolution double spend")
	}
	concurrent("link", link(115018, 2), 8)
	if gameplay.Get(load(), gameplay.Key(13071, 1)) != 0 || gameplay.Get(load(), gameplay.Key(7071, 115018)) != 2 {
		t.Fatal("duplicate formation")
	}
	// Stage four first consumes evolution material, then requires star cards.
	// The route transaction must roll back the first deduction if cards are absent.
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(33071, 115018), 3)
		r.Set(gameplay.Key(3071, 115018), 26)
		r.Set(gameplay.Key(13005, 110232), 10000)
		r.Set(gameplay.Key(13005, 115018), 0)
		for part := int64(1); part <= 4; part++ {
			r.Set(gameplay.Key(32071, 1150180+part), 25)
		}
	})
	check("evolve", tid(115018), false)
	if gameplay.Get(load(), gameplay.Key(33071, 115018)) != 3 || gameplay.Get(load(), gameplay.Key(13005, 110232)) != 10000 {
		t.Fatal("partial evolution cost committed")
	}
	check("releaseLink", map[string]any{"slot": int64(2)}, true)
	check("link", link(115018, 1), true)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(13071, 1)) != 115018 || gameplay.Get(saved, gameplay.Key(7071, 115018)) != 1 || gameplay.Get(saved, gameplay.Key(33071, 115018)) != 3 {
		t.Fatal("reopen lost pet state", err)
	}
}
