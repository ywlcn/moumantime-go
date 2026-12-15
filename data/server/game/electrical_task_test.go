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

func TestElectricalConcurrentDonateClaimAndReopen(t *testing.T) {
	file, dir := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"), t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file != "" {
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
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("electrical-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	last := int64(0)
	for _, row := range cfg.Tables["ElectricalTask"] {
		if row.N("step") == 1 {
			last = row.N("tid")
		}
	}
	row := cfg.Get("ElectricalTask", last)
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5059), 1)
		r.Set(11007, last-1)
		r.Set(gameplay.Key(13005, row.N("cost_item")), row.N("cost_count"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, data any) (message.Result, error) {
		reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "leader", Operation: op, Data: data})
	}
	race := func(op string, data any, want int) {
		var wg sync.WaitGroup
		results := make(chan bool, 2)
		errs := make(chan error, 2)
		for _, s := range []*storage.Store{a, b} {
			wg.Add(1)
			go func(s *storage.Store) {
				defer wg.Done()
				out, err := call(s, op, data)
				errs <- err
				results <- out.Response.Code == nil
			}(s)
		}
		wg.Wait()
		close(results)
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for ok := range results {
			if ok {
				n++
			}
		}
		if n != want {
			t.Fatalf("%s successful %d want %d", op, n, want)
		}
	}
	out, err := call(a, "electricalTaskGainAward", map[string]any{"tid": int64(1)})
	if err != nil || out.Response.Code == nil {
		t.Fatal("early claim", err)
	}
	race("electricalTaskFinish", nil, 1)
	race("electricalTaskGainAward", map[string]any{"tid": int64(1)}, 2)
	c := open()
	defer c.Close()
	loaded, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, 11007) != last || gameplay.Get(loaded, gameplay.Key(12007, 1)) != 1 || gameplay.Get(loaded, gameplay.Key(13005, 110314)) != 1 || gameplay.Get(loaded, gameplay.Key(13005, row.N("cost_item"))) != 0 {
		t.Fatal("donation or stage reward lost/duplicated")
	}
}
