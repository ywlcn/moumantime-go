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

func TestOneKeyTeamConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("one-key-team-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "giant", Operation: op, Data: data})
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

	slots, giants := []any{}, []any{}
	owned := []int64{102001, 102002, 102003, 102004}
	for _, row := range cfg.Tables["GiantTeam"] {
		if row.N("type") != 0 {
			continue
		}
		slots = append(slots, row.N("tid"))
		id := int64(0)
		if len(giants) < len(owned) {
			id = owned[len(giants)]
		}
		giants = append(giants, id)
	}
	mutate(func(r *storage.Role) {
		r.Set(5001, 29)
		for _, id := range owned {
			r.Set(gameplay.Key(1022, id), 1)
			r.Set(gameplay.Key(2022, id), 30)
		}
	})
	request := map[string]any{"teamTidList": slots, "giantTidList": giants, "etype": int64(0)}
	concurrent("setTeamGiant", request, 8)
	for i, id := range owned {
		if gameplay.Get(load(), gameplay.Key(1024, int64(i+1))) != id {
			t.Fatal("one-key team missing", i)
		}
	}
	bad := append([]any(nil), giants...)
	bad[24] = owned[3]
	bad[3] = int64(0)
	check("setTeamGiant", map[string]any{"teamTidList": slots, "giantTidList": bad, "etype": int64(0)}, false)
	if gameplay.Get(load(), gameplay.Key(1024, 4)) != owned[3] || gameplay.Get(load(), gameplay.Key(1024, 25)) != 0 {
		t.Fatal("locked-slot rejection partially wrote")
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range owned {
		if gameplay.Get(saved, gameplay.Key(1024, int64(i+1))) != id {
			t.Fatal("one-key reopen", i)
		}
	}
}
