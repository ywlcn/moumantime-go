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

func TestPetPotentialConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("pet-potential-%d", time.Now().UnixNano())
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

	request := map[string]any{"tid": int64(115011)}
	check("activatePotential", request, false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 970), 1)
		r.Set(gameplay.Key(1071, 115011), 1)
		r.Set(gameplay.Key(2071, 115011), 1)
		r.Set(gameplay.Key(41071, 115011), 1500)
	})
	concurrent("activatePotential", request, 1)
	if gameplay.Get(load(), gameplay.Key(40071, 115011)) != 1 || gameplay.Get(load(), gameplay.Key(41071, 115011)) != 0 {
		t.Fatal("potential duplicate spend")
	}
	check("assistantAutoUpgradePotential", nil, false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 5901), 1)
		r.Set(gameplay.Key(4004, 5901), time.Now().Unix()-8*86400)
		r.Set(gameplay.Key(41071, 115011), 9000)
	})
	concurrent("assistantAutoUpgradePotential", nil, 8)
	if gameplay.Get(load(), gameplay.Key(40071, 115011)) != 3 || gameplay.Get(load(), gameplay.Key(41071, 115011)) != 0 {
		t.Fatal("bulk potential cost")
	}
	check("activatePotential", request, false)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(40071, 115011)) != 3 || gameplay.Get(saved, gameplay.Key(41071, 115011)) != 0 {
		t.Fatal("potential reopen", err)
	}
}
