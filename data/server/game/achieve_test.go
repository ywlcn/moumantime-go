package game_test

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestAchievementConcurrentRewardAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("achieve-night-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 106), 1)
		r.Set(1007, 1)
		r.Set(gameplay.Key(13005, 110128), 10)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, data any) (message.Result, error) {
		reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "achieve", Operation: op, Data: data})
	}
	load := func(s *storage.Store) *storage.Role {
		x, err := s.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	race := func(op string, data any) {
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, s := range []*storage.Store{a, b} {
			wg.Add(1)
			go func(s *storage.Store) {
				defer wg.Done()
				out, err := call(s, op, data)
				if err == nil && out.Response.Code != nil {
					err = fmt.Errorf("refused: %v", out.Response.Code)
				}
				errs <- err
			}(s)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	coin := gameplay.Get(r, gameplay.Key(13005, 101000))
	race("activeAchieve", map[string]any{"tid": int64(1)})
	x := load(b)
	if gameplay.Get(x, gameplay.Key(2035, 1)) != 1 || gameplay.Get(x, gameplay.Key(13005, 110128)) != 9 || gameplay.Get(x, gameplay.Key(13005, 101000)) != coin+10 {
		t.Fatal("activation duplicated or lost")
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		_, args := gameplay.Args(cfg.Get("AchieveTask", 112)["con"])
		r.Set(gameplay.Key(13005, 100000), gameconfig.Number(args[0]))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	entry := func(kind, index int64) any { return map[string]any{"tid": kind, "index": index} }
	before := gameplay.Get(load(a), gameplay.Key(13005, 110124))
	for _, data := range []any{[]any{entry(35, 3)}, []any{entry(35, 2), entry(-1, 1)}, []any{entry(35, 2), entry(35, 2)}} {
		out, err := call(a, "gainTaskReward", data)
		if err != nil || out.Response.Code == nil {
			t.Fatal("invalid batch accepted", err)
		}
		if gameplay.Get(load(a), gameplay.Key(12035, 35)) != 0 || gameplay.Get(load(a), gameplay.Key(13005, 110124)) != before {
			t.Fatal("failed batch mutated")
		}
	}
	race("gainTaskReward", []any{entry(35, 2)})
	c := open()
	defer c.Close()
	x = load(c)
	if gameplay.Get(x, gameplay.Key(12035, 35)) != 2 || gameplay.Get(x, gameplay.Key(13005, 110124)) != before+2 || gameplay.Get(x, gameplay.Key(13005, 110128)) != 11 {
		t.Fatal("task rewards duplicated or not persisted")
	}
	out, err := call(c, "gainTaskReward", []any{entry(35, 1)})
	if err != nil || out.Response.Code != nil {
		t.Fatal("old retry failed", err)
	}
	if gameplay.Get(load(c), gameplay.Key(12035, 35)) != 2 {
		t.Fatal("old retry rewound progress")
	}
}
