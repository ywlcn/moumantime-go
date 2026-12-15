package game_test

import (
	"fmt"
	"os"
	"reflect"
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

func TestPetLuckPoolClaimConcurrentAndReopen(t *testing.T) {
	dir, file := t.TempDir(), os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file == "" {
			s, err = storage.New(dir)
		} else {
			s, err = storage.OpenConfig(file)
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
	account := fmt.Sprintf("pet-luck-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := func(s *storage.Store) *message.Registry {
		return game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	}
	ra, rb := reg(a), reg(b)
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "pet", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s %v: %v %v", op, data, out.Response.Code, err)
		}
	}
	mutate := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := a.Transaction(account, initial, func(p *storage.Role) error { fn(p); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		p, err := a.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	list := func(p *storage.Role) []int64 {
		var out []int64
		for i := int64(0); i < 10; i++ {
			out = append(out, gameplay.Get(p, gameplay.Key(16071, i)))
		}
		return out
	}
	request := func(ids ...int64) any {
		v := make([]any, len(ids))
		for i, id := range ids {
			v[i] = id
		}
		return map[string]any{"tidList": v}
	}
	check("refreshLuckList", nil, false)
	mutate(func(p *storage.Role) { p.Set(gameplay.Key(2004, 970), 1); p.Set(31071, 99) })
	check("refreshLuckList", nil, false)
	mutate(func(p *storage.Role) { p.Set(31071, 100) })
	check("refreshLuckList", map[string]any{"seed": 1}, false)
	check("refreshLuckList", nil, true)
	saved := list(load())
	for _, id := range saved {
		row := cfg.Get("Pet", id)
		if row == nil || row.B("pool_ban") || row.B("holy") || (row.N("quality") != 5 && row.N("quality") != 6) {
			t.Fatal("invalid random pool", saved)
		}
	}
	check("refreshLuckList", map[string]any{}, true)
	if !reflect.DeepEqual(saved, list(load())) {
		t.Fatal("refresh rerolled saved list")
	}
	for _, data := range []any{nil, map[string]any{}, request(), request(115034), request(saved[0], saved[0]), map[string]any{"tidList": []any{1.5}}} {
		check("getLuckPet", data, false)
	}
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := ra
			if i%2 != 0 {
				target = rb
			}
			out, err := call(target, "getLuckPet", request(saved[0]))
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
	p := load()
	if success != 1 || gameplay.Get(p, 31071) != 0 || gameplay.Get(p, gameplay.Key(2005, saved[0])) != 1 || gameplay.Get(p, gameplay.Key(1071, saved[0])) != 1 {
		t.Fatal("claim duplicated or lost", success)
	}
	for _, id := range list(p) {
		if id != 0 {
			t.Fatal("candidate list not consumed")
		}
	}
	// Revealed mode gives every currently allowed quality-six pet; only a
	// single chosen pet may be repeated in the original ten-capture request.
	mutate(func(p *storage.Role) { p.Set(29063, 1); p.Set(gameplay.Key(2004, 6306), 1); p.Set(31071, 1000) })
	check("refreshLuckList", nil, true)
	saved = list(load())
	seen := map[int64]bool{}
	for i, id := range saved {
		if i >= 7 {
			if id != 0 {
				t.Fatal("extra revealed slot")
			}
			continue
		}
		row := cfg.Get("Pet", id)
		if row == nil || row.N("quality") != 6 || row.B("pool_ban") || row.B("holy") || seen[id] {
			t.Fatal("invalid revealed list", saved)
		}
		seen[id] = true
	}
	ids := make([]int64, 10)
	for i := range ids {
		ids[i] = saved[0]
	}
	ids[9] = saved[1]
	check("getLuckPet", request(ids...), false)
	ids[9] = saved[0]
	// A downstream reward overflow must not spend luck or clear candidates.
	mutate(func(p *storage.Role) { p.Set(gameplay.Key(2005, saved[0]), int64(9007199254740991)) })
	check("getLuckPet", request(ids...), false)
	if gameplay.Get(load(), 31071) != 1000 || !reflect.DeepEqual(saved, list(load())) {
		t.Fatal("failed grant consumed state")
	}
	mutate(func(p *storage.Role) { p.Set(gameplay.Key(2005, saved[0]), 0) })
	check("getLuckPet", request(ids...), true)
	check("getLuckPet", request(ids...), false)
	c := open()
	defer c.Close()
	p, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, 31071) != 0 || gameplay.Get(p, gameplay.Key(2005, saved[0])) != 10 {
		t.Fatal("batch grant lost on reopen")
	}
	for _, id := range list(p) {
		if id != 0 {
			t.Fatal("consumed list restored")
		}
	}
}
