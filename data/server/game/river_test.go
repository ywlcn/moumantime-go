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

func TestRiverUpgradeProtocolConcurrentAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
	reg2 := reg
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		second := open()
		defer second.Close()
		reg2 = game.New(&message.Context{Store: second, Initialize: user.Initial, Engine: e}).Registry
	}
	stamp := time.Now().UnixNano()
	account := fmt.Sprintf("river-upgrade-%d", stamp)
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := store.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(gameplay.Key(13005, 101000), 1000)
		r.Set(6165, 60)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call := func(module, op string, data any) (message.Result, error) {
		return reg.Dispatch(s, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
	}
	out, err := call("river", "upgrade", nil)
	if err != nil || out.Response.Code == nil {
		t.Fatal("nonmember accepted", err)
	}
	out, err = call("union", "create", map[string]any{"name": fmt.Sprintf("%06x", stamp%0xffffff), "flag": int64(1), "declare": "训练验证"})
	if err != nil || out.Response.Code != nil {
		t.Fatal("create fixture", out.Response.Code, err)
	}
	for _, data := range []any{[]any{}, "", map[string]any{"count": 600}, map[string]any{"level": 500}} {
		out, err := call("river", "upgrade", data)
		if err != nil || out.Response.Code == nil {
			t.Fatal("invalid payload accepted", data, err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := reg
			if i%2 != 0 {
				target = reg2
			}
			out, err := target.Dispatch(s, proto.Request{Sequence: 1, Module: "river", Operation: "upgrade"})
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
		t.Fatal("threshold allowed extra upgrades", success)
	}
	store2 := open()
	defer store2.Close()
	r, err = store2.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(r, 3165) != 1 || gameplay.Get(r, 6165) != 60 || gameplay.Get(r, gameplay.Key(13005, 101000)) != 500 {
		t.Fatal("upgrade persistence or balance mismatch", err)
	}
}
