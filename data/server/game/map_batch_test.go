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

func TestMapBatchFinishConcurrentAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("mapbatch-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "mapEvent", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

	now := time.Now()
	e.Now = func() time.Time { return now }
	ids := []any{int64(1301), int64(1101), int64(1201), int64(1401), int64(1001)}
	payload := map[string]any{"tidList": ids}
	check("batchFinish", payload, false)
	mutate(func(r *storage.Role) {
		for _, raw := range ids {
			r.Set(gameplay.Key(6010, gameconfig.Number(raw)), 1)
		}
		r.Set(gameplay.Key(6010, 1001), 2)
		r.Set(gameplay.Key(17010, 1001), now.Unix()+60)
		r.Set(gameplay.Key(13005, 110022), int64(9007199254740991))
	})
	check("batchFinish", payload, false)
	if gameplay.Get(load(), gameplay.Key(23010, 1301)) != 0 || gameplay.Get(load(), gameplay.Key(13005, 110124)) != 0 {
		t.Fatal("batch failure committed partial rewards")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110022), 0) })
	check("batchFinish", map[string]any{"tidList": []any{int64(1301), int64(1301)}}, false)
	check("batchFinish", map[string]any{"tidList": []any{int64(1301), int64(999999)}}, false)
	var wg sync.WaitGroup
	counts := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, err := call(reg, "batchFinish", payload)
			if err != nil || out.Response.Code != nil {
				t.Error("batch", out.Response.Code, err)
				return
			}
			counts <- len(out.Response.Data.(map[string]any)["dataList"].([]any))
		}(i)
	}
	wg.Wait()
	close(counts)
	total := 0
	for n := range counts {
		total += n
	}
	if total != 4 {
		t.Fatal("batch duplicate/missing results", total)
	}
	r = load()
	if gameplay.Get(r, gameplay.Key(13005, 110124)) != 5 || gameplay.Get(r, gameplay.Key(13005, 110022)) != 20 || gameplay.Get(r, gameplay.Key(6010, 1001)) != 2 {
		t.Fatal("batch rewards or pending appointment changed")
	}
	now = now.Add(61 * time.Second)
	check("batchFinish", payload, true)
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 110124)) != 6 || gameplay.Get(saved, gameplay.Key(13005, 110008)) != 1 || gameplay.Get(saved, gameplay.Key(6010, 1001)) != 4 {
		t.Fatal("appointment/reopen", err)
	}
	check("batchFinish", payload, true)
	if gameplay.Get(load(), gameplay.Key(13005, 110124)) != 6 {
		t.Fatal("replay repeated rewards")
	}
}
