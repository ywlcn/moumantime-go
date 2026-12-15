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

func TestSchoolTaskConcurrentRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("school-finish-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "school", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

	check("finishTask", nil, false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 3101), 1)
		r.Set(gameplay.Key(1112, 702), true)
		r.Set(10112, 1)
		r.Set(11112, 0)
		r.Set(23112, 5)
	})
	check("finishTask", map[string]any{"tid": 1}, false)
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

	concurrent("finishTask", nil, 1)
	if gameplay.Get(load(), 10112) != 2 || gameplay.Get(load(), gameplay.Key(13005, 110198)) != 3000 || gameplay.Get(load(), gameplay.Key(13005, 110203)) != 30 {
		t.Fatal("duplicate school rewards")
	}
	// Hidden reward overflow must roll back the visible reward and task cursor.
	mutate(func(r *storage.Role) {
		r.Set(10112, 7)
		r.Set(11112, 0)
		r.Set(23112, 2)
		r.Set(gameplay.Key(13005, 110203), int64(9007199254740991))
	})
	check("finishTask", nil, false)
	if gameplay.Get(load(), 10112) != 7 || gameplay.Get(load(), gameplay.Key(13005, 110198)) != 3000 {
		t.Fatal("partial school award committed")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110203), 30) })
	concurrent("finishTask", nil, 1)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, 10112) != 8 || gameplay.Get(saved, gameplay.Key(13005, 110198)) != 6500 || gameplay.Get(saved, gameplay.Key(13005, 110203)) != 35 {
		t.Fatal("school reopen", err)
	}
}
