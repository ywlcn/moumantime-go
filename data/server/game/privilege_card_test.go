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

func TestPrivilegeCardDailyConcurrentRollbackAndReopen(t *testing.T) {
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
	second := store
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		second = open()
		defer second.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	ra := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
	rb := game.New(&message.Context{Store: second, Initialize: user.Initial, Engine: e}).Registry
	account := fmt.Sprintf("card-claim-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := store.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call := func(reg *message.Registry, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "privilegeCard", Operation: "getAward", Data: data})
	}
	check := func(data any, success bool) {
		t.Helper()
		out, err := call(ra, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	req := func(kind int64) any { return map[string]any{"type": kind} }
	mutate := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := store.Transaction(account, initial, func(r *storage.Role) error { fn(r); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		r, err := store.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	check(req(1), false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2004, 1006), 1) })
	for _, kind := range []int64{1, 2, 7, 8, 9, 10, 0, 3, 6, 11} {
		check(req(kind), false)
	}
	mutate(func(r *storage.Role) {
		r.Set(1025, now.Unix()+864000)
		r.Set(4025, 1)
		for _, k := range []int64{7, 8, 9, 10} {
			r.Set(gameplay.Key(9025, k), now.Unix()+864000)
		}
	})
	check(req(7), false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2004, 8024), 1) })
	for _, data := range []any{nil, []any{}, map[string]any{}, map[string]any{"type": 1.5}, map[string]any{"type": 1, "end": now.Unix() + 86400}} {
		check(data, false)
	}
	// Fail the second grant after the first currency grant to prove transaction rollback.
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110124), int64(9007199254740991)) })
	before := gameplay.Get(load(), gameplay.Key(13005, 101000))
	check(req(1), false)
	if gameplay.Get(load(), 2025) != 0 || gameplay.Get(load(), gameplay.Key(13005, 101000)) != before {
		t.Fatal("partial reward persisted")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 110124), 0) })
	want := map[int64]int64{}
	for _, kind := range []int64{1, 2, 7, 8, 9, 10} {
		row := cfg.Get("Privilege", kind)
		for _, id := range row.A("reward_item") {
			k := gameconfig.Number(id)
			if _, ok := want[k]; !ok {
				want[k] = gameplay.Get(load(), gameplay.Key(13005, k))
			}
		}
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
				out, err := call(reg, req(kind))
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
			t.Fatal("daily claim duplicated", kind, success)
		}
		for i, id := range row.A("reward_item") {
			want[gameconfig.Number(id)] += gameconfig.Number(row.A("reward_value")[i])
		}
	}
	third := open()
	defer third.Close()
	saved, err := third.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for id, count := range want {
		if gameplay.Get(saved, gameplay.Key(13005, id)) != count {
			t.Fatalf("reward %d mismatch", id)
		}
	}
	for _, key := range []int64{2025, 3025, gameplay.Key(10025, 7), gameplay.Key(10025, 8), gameplay.Key(10025, 9), gameplay.Key(10025, 10)} {
		if gameplay.Get(saved, key) != now.Unix() {
			t.Fatal("claim time missing", key)
		}
	}
	now = now.Add(24 * time.Hour)
	for _, kind := range []int64{1, 2, 7, 8, 9, 10} {
		check(req(kind), true)
		check(req(kind), false)
	}
	now = now.Add(24 * time.Hour)
	// Month remains claimable at exact expiry; week cards stop at expiry day start.
	mutate(func(r *storage.Role) { r.Set(1025, now.Unix()); r.Set(gameplay.Key(9025, 7), now.Unix()+1) })
	check(req(1), true)
	check(req(7), false)
	now = now.Add(time.Second)
	mutate(func(r *storage.Role) { r.Set(2025, 0) })
	check(req(1), false)
	mutate(func(r *storage.Role) { r.Set(3025, now.Unix()+86400) })
	check(req(2), false)
}
