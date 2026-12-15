package game_test

import (
	"encoding/json"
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

	"github.com/vmihailenco/msgpack/v5"
)

func TestSchoolBooksRoutesAtomicReadingAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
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
	registry := func(s *storage.Store) *message.Registry {
		return game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	}
	ra, rb := registry(a), registry(b)
	account := fmt.Sprintf("school-books-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 17, Module: "school", Operation: op, Data: data})
	}
	check := func(op string, data any, want bool) message.Result {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != want || out.Response.Sequence != 17 {
			t.Fatalf("%s: %+v %v", op, out, err)
		}
		return out
	}
	read := func(id, n int64) any { return map[string]any{"bookTid": id, "count": n} }
	// Find original-config readers; keep only these owned to make reward checks exact.
	reader := func(book int64) int64 {
		for _, g := range cfg.Tables["Giant"] {
			for _, x := range g.A("school_trends") {
				for _, y := range cfg.Get("SchoolBook", book).A("school_trends") {
					if gameconfig.Number(x) == gameconfig.Number(y) {
						return g.N("tid")
					}
				}
			}
		}
		t.Fatal("missing reader")
		return 0
	}
	g1 := reader(1)
	check("bookUnlock", int64(1), false)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 3101), 1)
		r.Set(gameplay.Key(2004, 3106), 1)
		r.Set(gameplay.Key(1112, 702), 1)
		r.Set(gameplay.Key(2112, 702), 2)
	})
	check("bookUnlock", int64(1), false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(2112, 702), 3) })
	// Obtain a reconciled baseline before adding the book's source-164 effect.
	check("readAllBook", nil, true)
	base := load()
	check("bookUnlock", int64(1), true)
	unlocked := load()
	if gameplay.Get(unlocked, 35112)-gameplay.Get(base, 35112) != 50000 || gameplay.Get(unlocked, 62099)-gameplay.Get(base, 62099) != 50000 {
		t.Fatal("book unlock missing school/total power")
	}
	check("bookUnlock", int64(1), true)
	if gameplay.Get(load(), 35112) != gameplay.Get(unlocked, 35112) {
		t.Fatal("duplicate unlock stacked power")
	}
	if gameplay.Get(load(), gameplay.Key(33112, 1)) != 0 {
		t.Fatal("unlock invented inventory")
	}
	for _, bad := range []any{1.5, map[string]any{"tid": 1}, int64(999999)} {
		check("bookUnlock", bad, false)
	}
	mutate(func(r *storage.Role) {
		for _, g := range cfg.Tables["Giant"] {
			r.Set(gameplay.Key(1022, g.N("tid")), 0)
		}
		r.Set(gameplay.Key(33112, 1), 3)
	})
	check("readBook", read(1, 1), false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(1022, g1), 1) })
	for _, bad := range []any{read(1, 0), read(1, -1), read(1, 4), read(1, 10001), read(2, 1), map[string]any{"bookTid": 1, "count": 1.5}, map[string]any{"bookTid": 1, "count": 1, "giantTid": g1}} {
		check("readBook", bad, false)
	}
	out := check("readBook", read(1, 2), true)
	if path := os.Getenv("SHIGUANG_SCHOOL_BOOK_WIRE"); path != "" {
		wire, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, wire, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := out.Response.Data.([]gameplay.SchoolBookRead)
	if len(data) != 1 || data[0].GiantTid != g1 || len(data[0].CostBookL) != 1 || data[0].CostBookL[0].Count != 2 || len(out.Response.Changed) == 0 {
		t.Fatal("client result/updates", out)
	}
	if gameplay.Get(load(), gameplay.Key(33112, 1)) != 1 || gameplay.Get(load(), gameplay.Key(13112, g1)) != 2000 {
		t.Fatal("wrong book debit/prestige")
	}
	// Eight competing requests for one book: exactly one reward, refusals remain usable.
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
			out, err := call(reg, "readBook", read(1, 1))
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
	if success != 1 || gameplay.Get(load(), gameplay.Key(13112, g1)) != 3000 {
		t.Fatal("duplicate consumption/reward", success)
	}
	check("readAllBook", nil, true)
	check("readAllBook", map[string]any{"count": 1}, false)
	// The second book overflows after an earlier book changed the transaction copy.
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(26112, 2), 1)
		r.Set(gameplay.Key(33112, 1), 2)
		r.Set(gameplay.Key(33112, 2), 2)
		for _, g := range cfg.Tables["Giant"] {
			r.Set(gameplay.Key(1022, g.N("tid")), 0)
			r.Set(gameplay.Key(13112, g.N("tid")), 0)
		}
		// Original Giant 102006 matches both books' trends.
		r.Set(gameplay.Key(1022, 102006), 1)
		r.Set(gameplay.Key(13112, 102006), int64(9007199254740991-2000))
	})
	before, _ := json.Marshal(load())
	check("readAllBook", nil, false)
	after, _ := json.Marshal(load())
	if string(before) != string(after) {
		t.Fatal("failed batch changed durable state")
	}
	mutate(func(r *storage.Role) {
		for _, g := range cfg.Tables["Giant"] {
			r.Set(gameplay.Key(13112, g.N("tid")), 0)
		}
	})
	out = check("readAllBook", map[string]any{}, true)
	var consumed, prestige int64
	for _, entry := range out.Response.Data.([]gameplay.SchoolBookRead) {
		if len(entry.CostBookL) == 0 {
			t.Fatal("empty animation entry")
		}
		for _, cost := range entry.CostBookL {
			consumed += cost.Count
			prestige += cost.Count * cfg.Get("SchoolBook", cost.BookTid).N("prestige")
		}
	}
	if consumed != 4 || prestige != 6000 {
		t.Fatal("wrong result", consumed, prestige)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, g := range cfg.Tables["Giant"] {
		sum += gameplay.Get(saved, gameplay.Key(13112, g.N("tid")))
	}
	if sum != 6000 || gameplay.Get(saved, gameplay.Key(33112, 1)) != 0 || gameplay.Get(saved, gameplay.Key(33112, 2)) != 0 {
		t.Fatal("reopen lost reading state")
	}
}
