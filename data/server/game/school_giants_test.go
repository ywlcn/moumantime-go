package game_test

import (
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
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

func TestSchoolGiantRoutesConcurrentRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("school-giants-%d", time.Now().UnixNano())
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
		return reg.Dispatch(session, proto.Request{Sequence: 23, Module: "school", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) message.Result {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success || out.Response.Sequence != 23 {
			t.Fatal(op, out.Response.Code, err)
		}
		return out
	}
	id := int64(102006)
	request := map[string]any{"tid": id}
	check("giantLvUp", request, false)
	mutate(func(r *storage.Role) {
		for _, mod := range []int64{3101, 3105, 3110, 3113} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		r.Set(gameplay.Key(1022, id), 1)
		r.Set(gameplay.Key(2022, id), 1)
		r.Set(gameplay.Key(13112, id), 44000)
	})
	for _, op := range []string{"giantLvUp", "giantStepUp", "giantLvUpOneKey"} {
		check(op, map[string]any{"tid": id, "prestige": 44000}, false)
		check(op, map[string]any{"tid": 102006.5}, false)
	}
	check("giantStepUp", request, false)
	check("giantLvUpAll", request, false)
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
			out, err := call(reg, "giantLvUpOneKey", request)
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
	if n != 1 || gameplay.Get(load(), gameplay.Key(9112, id)) != 1 || gameplay.Get(load(), gameplay.Key(13112, id)) != 0 {
		t.Fatal("duplicate upgrade", n)
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13112, id), 2000) })
	check("giantLvUp", request, false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13112, id), 6000) })
	out := check("giantLvUp", request, true)
	if len(out.Response.Changed) == 0 || out.Response.Data.(int64)/10 != id {
		t.Fatal("missing animation/delta")
	}
	// The second actor's newly activated skill fails after both upgrades. The
	// post-mutation Sync must roll back every debit and level in this transaction.
	other := int64(102010)
	mutate(func(r *storage.Role) {
		r.Set(gameplay.Key(13112, id), 150000)
		r.Set(gameplay.Key(1022, other), 1)
		r.Set(gameplay.Key(13112, other), 44000)
	})
	effect := cfg.Get("GiantEffect", other)
	originalSkills := effect["school_star_skills"]
	effect["school_star_skills"] = []any{int64(999999999)}
	before, _ := json.Marshal(load())
	check("giantLvUpAll", nil, false)
	after, _ := json.Marshal(load())
	if string(before) != string(after) {
		t.Fatal("partial all-giant upgrade persisted")
	}
	effect["school_star_skills"] = originalSkills
	result := check("giantLvUpAll", nil, true)
	all := result.Response.Data.([]gameplay.SchoolGiantUpgrade)
	if path := os.Getenv("SHIGUANG_SCHOOL_GIANT_WIRE"); path != "" {
		wire, err := msgpack.Marshal(result.Response)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, wire, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if len(all) != 2 || all[0].GiantTid != id || all[0].EndStep != 2 || all[1].EndStep != 1 {
		t.Fatal("client all-giant result", all)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(9112, id)) != 2 || gameplay.Get(saved, gameplay.Key(9112, other)) != 1 || gameplay.Get(saved, gameplay.Key(13112, id)) != 6000 {
		t.Fatal("upgrade lost on reopen", err)
	}
}
