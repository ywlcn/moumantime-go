package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSageDivineConcurrentPaymentRewardAndReopen(t *testing.T) { testSageDivine(t, false) }
func TestSageDivineOfficialHandlers(t *testing.T)                 { testSageDivine(t, true) }
func testSageDivine(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	acc := fmt.Sprintf("sage-divine-%d", time.Now().UnixNano())
	r, err := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 942), true)
		r.Set(gameplay.Key(13005, 110220), 220)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := func(s *storage.Store) *message.Registry {
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		r := message.NewRegistry()
		if formal {
			m.RegisterHandlers(r)
		} else {
			m.registerSageDivine(r)
		}
		return r
	}
	ra, rb := reg(a), reg(b)
	session := &message.Session{Account: acc, RoleID: r.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "sageDivine", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	if call(ra, "happen", map[string]any{"combo": 10}).Response.Code == nil {
		t.Fatal("locked ten accepted")
	}
	run := func(op, key string, n int64) message.Result {
		var wg sync.WaitGroup
		var wins atomic.Int64
		var mu sync.Mutex
		var result message.Result
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				rr := ra
				if i%2 == 1 {
					rr = rb
				}
				out := call(rr, op, map[string]any{key: n})
				if out.Response.Code == nil {
					wins.Add(1)
					mu.Lock()
					result = out
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatalf("%s %d successes", op, wins.Load())
		}
		return result
	}
	paid := run("happen", "combo", 1)
	saved, err := b.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 110220)) != 200 || gameplay.Get(saved, 3319) != 1 {
		t.Fatal("payment not saved", err)
	}
	if call(ra, "happen", map[string]any{"combo": 1}).Response.Code == nil {
		t.Fatal("overwrote paid pending draw")
	}
	for _, data := range []any{map[string]any{"eventIndex": -1}, map[string]any{"eventIndex": 5}, map[string]any{"eventIndex": 1, "x": 1}} {
		if call(ra, "divine", data).Response.Code == nil {
			t.Fatal("invalid event accepted")
		}
	}
	// Close and reopen between payment and reveal: the committed deck survives.
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
	}
	c := open()
	defer c.Close()
	ra = reg(c)
	if b == a {
		rb = ra
	}
	reveals := []message.Result{}
	for i := int64(0); i < 5; i++ {
		saved, err = c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(saved, 3319) == 0 {
			break
		}
		reveals = append(reveals, run("divine", "eventIndex", i))
	}
	saved, err = c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 3319) != 0 || gameplay.Get(saved, 6319) != 1 || gameplay.Get(saved, gameplay.Key(13005, 173201)) < 50 || gameplay.Get(saved, gameplay.Key(13005, 173202)) < 5 {
		t.Fatal("actual configured reward missing")
	}
	if path := os.Getenv("SHIGUANG_SAGE_DIVINE_FIXTURE"); path != "" {
		raw, er := json.MarshalIndent(map[string]any{"paid": paid, "reveals": reveals, "attributes": saved.Attributes}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	before := gameplay.Get(saved, gameplay.Key(13005, 173201))
	for i := int64(0); i < 5; i++ {
		if call(ra, "divine", map[string]any{"eventIndex": i}).Response.Code == nil {
			t.Fatal("duplicate reward")
		}
	}
	after, err := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(after, gameplay.Key(13005, 173201)) != before {
		t.Fatal("duplicate mutated assets", err)
	}
}
