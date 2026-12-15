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

func TestPetCaptureConcurrentWishAndLuck(t *testing.T) {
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
	now := time.Unix(1800000000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	ra := game.New(&message.Context{Store: a, Initialize: user.Initial, Engine: e}).Registry
	rb := game.New(&message.Context{Store: b, Initialize: user.Initial, Engine: e}).Registry
	account := fmt.Sprintf("pet-capture-%d", time.Now().UnixNano())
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
	request := func(count int64, ad bool) any { return map[string]any{"count": count, "isAd": ad} }
	call := func(reg *message.Registry, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "pet", Operation: "catchPet", Data: data})
	}
	check := func(data any, success bool) any {
		t.Helper()
		out, err := call(ra, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(data, out.Response.Code, err)
		}
		return out.Response.Data
	}
	check(request(1, false), false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 970), 1)
		r.Set(gameplay.Key(13005, 110240), 1)
		r.Set(5071, 115018)
	})
	for _, data := range []any{nil, request(0, false), request(2, false), request(10, false), request(10, true), map[string]any{"count": 1, "isAd": false, "pet": 115018}} {
		check(data, false)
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
			out, err := call(reg, request(1, false))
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
	if success != 1 || gameplay.Get(load(), 31071) != 1 || gameplay.Get(load(), 12071) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110240)) != 0 {
		t.Fatal("capture cost/counters duplicated", success)
	}
	check(request(1, true), true)
	check(request(1, true), true)
	check(request(1, true), false)
	now = now.Add(24 * time.Hour)
	check(request(1, true), true)
	// Controlled in-memory pool fixture exercises wish override, first/full
	// metadata and rollback deterministically; extracted cfg556 files are untouched.
	var myth gameconfig.Row
	for _, row := range cfg.Tables["PetRandom"] {
		if row.N("pet") == 115019 {
			myth = row
		}
	}
	if myth == nil {
		t.Fatal("myth fixture absent")
	}
	original := cfg.Tables["PetRandom"]
	cfg.Tables["PetRandom"] = []gameconfig.Row{myth}
	mutate(func(r *storage.Role) {
		r.Set(6071, 2)
		r.Set(gameplay.Key(13005, 110240), 100)
		r.Set(gameplay.Key(2005, 115018), int64(9007199254740991))
	})
	before := gameplay.Get(load(), 31071)
	check(request(1, false), false)
	if gameplay.Get(load(), 6071) != 2 || gameplay.Get(load(), 31071) != before || gameplay.Get(load(), gameplay.Key(13005, 110240)) != 100 {
		t.Fatal("failed reward consumed capture")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2005, 115018), 0); r.Set(gameplay.Key(1071, 115018), 0) })
	out := check(request(1, false), true).([]gameplay.PetCapture)
	if len(out) != 1 || out[0].TID != myth.N("tid") || out[0].Pet != 115018 || !out[0].First || out[0].Full || gameplay.Get(load(), 6071) != 0 {
		t.Fatal("wish response mismatch", out)
	}
	mutate(func(r *storage.Role) { r.Set(6071, 2); r.Set(gameplay.Key(3071, 115018), 1000000) })
	stone := gameplay.Get(load(), gameplay.Key(13005, 110239))
	out = check(request(1, false), true).([]gameplay.PetCapture)
	if !out[0].Full || out[0].First || gameplay.Get(load(), gameplay.Key(13005, 110239)) != stone+cfg.Get("Pet", 115018).N("replace_count") {
		t.Fatal("max star conversion mismatch", out)
	}
	cfg.Tables["PetRandom"] = original
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2004, 976), 1); r.Set(31071, 90) })
	out = check(request(10, false), true).([]gameplay.PetCapture)
	if len(out) != 10 || gameplay.Get(load(), 31071) != 100 {
		t.Fatal("batch/luck chain mismatch")
	}
	result, err := ra.Dispatch(session, proto.Request{Sequence: 2, Module: "pet", Operation: "refreshLuckList"})
	if err != nil || result.Response.Code != nil {
		t.Fatal("capture did not unlock luck draw", err)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, 31071) != 100 || gameplay.Get(saved, 16071) == 0 || gameplay.Get(saved, gameplay.Key(13005, 110240)) != 88 {
		t.Fatal("capture reopen mismatch", err)
	}
}
