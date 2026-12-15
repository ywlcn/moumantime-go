package progression

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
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

func TestWarSupplyRegisteredConcurrentRollbackReopenAndSummon(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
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
	acc := fmt.Sprintf("war-supply-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(acc) }
	actor, err := a.Transaction(acc, init, func(r *storage.Role) error {
		r.Set(3061, now.Unix()-8*86400)
		r.Set(gameplay.Key(2004, 5006), true)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(13005, 110363), 1)
		return e.WarFoundationSync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	wires := map[string]string{}
	save := func(key string, value any) {
		raw, er := msgpack.Marshal(value)
		if er != nil {
			t.Fatal(er)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, err := actor.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("initial", snap)
	contexts := map[*storage.Store]*message.Context{}
	mk := func(s *storage.Store) *message.Registry {
		ctx := contexts[s]
		if ctx == nil {
			ctx = &message.Context{Store: s, Engine: e, Initialize: user.Initial}
			contexts[s] = ctx
		}
		m := &Module{Context: ctx}
		reg := message.NewRegistry()
		m.registerWarSupply(reg)
		m.registerWarMass(reg, acc+"-unused-world")
		return reg
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, module, op string, args any) message.Result {
		session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
		out, er := reg.Dispatch(session, proto.Request{Sequence: 31, Module: module, Operation: op, Data: args})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	for _, args := range []any{map[string]any{"count": 1.5}, map[string]any{"count": int64(-1)}, map[string]any{"count": int64(1), "extra": true}} {
		if call(ra, "war", "exchangeFood", args).Response.Code == nil {
			t.Fatal("invalid exchange accepted")
		}
	}
	if call(ra, "warSupport", "produceAccelerate", map[string]any{"count": int64(1)}).Response.Code == nil {
		t.Fatal("scalar schema ignored")
	}
	abort := errors.New("abort after supply mutation")
	rollback := func(op string) {
		_, er := a.Transaction(acc, init, func(r *storage.Role) error {
			if _, er := e.WarSupply(r, op, 1); er != nil {
				return er
			}
			return abort
		})
		if !errors.Is(er, abort) {
			t.Fatal("rollback failed", er)
		}
	}
	parallel := func(key, module, op string, args any) {
		var n atomic.Int64
		var wg sync.WaitGroup
		var lock sync.Mutex
		var success message.Result
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				reg := ra
				if i%2 == 1 {
					reg = rb
				}
				out := call(reg, module, op, args)
				if out.Response.Code == nil {
					n.Add(1)
					lock.Lock()
					success = out
					lock.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if n.Load() != 1 {
			t.Fatal(key, "success count", n.Load())
		}
		save(key, success.Response)
	}
	rollback("exchangeFood")
	r, err := b.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 110363)) != 1 || gameplay.Get(r, gameplay.Key(13005, 110389)) != 0 {
		t.Fatal("exchange rollback leaked", err)
	}
	parallel("exchange", "war", "exchangeFood", map[string]any{"count": int64(1)})
	rollback("produceAccelerate")
	r, err = b.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(r, 79041) != 0 || gameplay.Get(r, gameplay.Key(13005, 110389)) != 1 {
		t.Fatal("reserve rollback leaked", err)
	}
	parallel("accelerate", "warSupport", "produceAccelerate", int64(1))
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(r, 79041) != 10000 || gameplay.Get(r, gameplay.Key(13005, 110389)) != 0 || gameplay.Get(r, gameplay.Key(13005, 110363)) != 0 {
		t.Fatal("reopen supply inventory", err)
	}
	snap, err = r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("reopen", snap)
	result := call(mk(c), "war", "summon", map[string]any{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}})
	if result.Response.Code != nil {
		t.Fatal("actual reserve not usable", result.Response)
	}
	save("summon", result.Response)
	r, err = c.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(r, 79041) != 9000 || gameplay.Get(r, gameplay.Key(90041, 1)) != 1000 {
		t.Fatal("summon did not consume acceleration", err)
	}
	_, err = c.Transaction(acc, init, func(r *storage.Role) error {
		r.Set(79041, 9007199254740991)
		r.Set(gameplay.Key(13005, 110389), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if call(mk(c), "warSupport", "produceAccelerate", int64(1)).Response.Code == nil {
		t.Fatal("overflow accepted")
	}
	r, err = c.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 110389)) != 1 || gameplay.Get(r, 79041) != 9007199254740991 {
		t.Fatal("overflow debit leaked", err)
	}
	if p := os.Getenv("SHIGUANG_WAR_SUPPLY_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
