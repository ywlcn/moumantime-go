package progression

import (
	"fmt"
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

type multiplayerALoad struct {
	store    *storage.Store
	dir      string
	reg      *message.Registry
	ctx      *message.Context
	sessions []*message.Session
	now      time.Time
}

func newMultiplayerALoad(tb testing.TB, count int) *multiplayerALoad {
	tb.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		tb.Fatal(err)
	}
	f := &multiplayerALoad{dir: tb.TempDir(), now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	f.store, err = storage.New(f.dir)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { f.store.Close() })
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1000)
		r.Set(gameplay.Key(2004, 5070), 1)
		r.Set(gameplay.Key(2004, 5037), 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(gameplay.Key(13005, 101000), 10000)
		if err := e.Sync(r); err != nil {
			panic(err)
		}
		return r
	}
	f.ctx = &message.Context{Store: f.store, Engine: e, Initialize: init}
	f.reg = message.NewRegistry()
	(&Module{Context: f.ctx}).RegisterHandlers(f.reg)
	for i := 0; i < count; i++ {
		account := fmt.Sprintf("multiplayer-a-load-%d", i)
		r, err := f.store.LoadOrCreate(account, func() *storage.Role { return init(account) })
		if err != nil {
			tb.Fatal(err)
		}
		s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
		f.sessions = append(f.sessions, s)
		for j, op := range []string{"budo", "fiveHill"} {
			operation := "enter"
			id := int64(864)
			if op == "fiveHill" {
				operation = "enterAct"
				id = 863
			}
			if err := f.call(s, int64(j+1), op, operation, id); err != nil {
				tb.Fatal(err)
			}
		}
	}
	return f
}

func (f *multiplayerALoad) call(s *message.Session, seq int64, module, op string, id int64) error {
	out, err := f.reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: map[string]any{"activityId": id}})
	if err != nil {
		return err
	}
	if out.Response.Code != nil {
		return fmt.Errorf("%s.%s refused: %v", module, op, out.Response.Code)
	}
	return nil
}

func BenchmarkMultiplayerARegistry(b *testing.B) {
	for _, module := range []string{"budo", "fiveHill"} {
		b.Run(module, func(b *testing.B) {
			f := newMultiplayerALoad(b, 16)
			op := "rank"
			id := int64(864)
			if module == "budo" {
				f.now = f.now.Add(4 * 24 * time.Hour)
				if err := f.call(f.sessions[0], 3, module, op, id); err != nil {
					b.Fatal(err)
				}
			} else {
				op = "enterAct"
				id = 863
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := f.call(f.sessions[i%16], int64(i+10), module, op, id); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Isolate gameplay computation using state produced through the real registry;
// this supplements, rather than replaces, the persisted end-to-end benchmark.
func BenchmarkMultiplayerABudoSettledCompute(b *testing.B) {
	f := newMultiplayerALoad(b, 16)
	f.now = f.now.Add(4 * 24 * time.Hour)
	if err := f.call(f.sessions[0], 3, "budo", "rank", 864); err != nil {
		b.Fatal(err)
	}
	w, err := f.store.LoadOrCreate("\x00system/budo/864/1", nil)
	if err != nil {
		b.Fatal(err)
	}
	r, err := f.store.LoadOrCreate(f.sessions[0].Account, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := f.ctx.Engine.BudoLocal(w, r, "rank", gameconfig.Row{"activityId": int64(864)}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestMultiplayerAConcurrentProductionLoad(t *testing.T) {
	const workers, rounds = 8, 8
	f := newMultiplayerALoad(t, workers)
	f.now = f.now.Add(4 * 24 * time.Hour)
	if err := f.call(f.sessions[0], 3, "budo", "rank", 864); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for _, s := range f.sessions {
		wg.Add(1)
		go func(s *message.Session) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				if err := f.call(s, int64(10+i*2), "budo", "rank", 864); err != nil {
					errs <- err
					return
				}
				if err := f.call(s, int64(11+i*2), "fiveHill", "buyPvpEnergy", 863); err != nil {
					errs <- err
					return
				}
			}
		}(s)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	elapsed := time.Since(start)
	t.Logf("workers=%d requests=%d elapsed=%s throughput=%.2f req/s", workers, workers*rounds*2, elapsed, float64(workers*rounds*2)/elapsed.Seconds())
	if t.Failed() {
		return
	}
	f.store.Close()
	var err error
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.ctx.Store = f.store
	for _, s := range f.sessions {
		r, err := f.store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(r, gameplay.Key(13005, 101000)) != 10000-rounds*10 || gameplay.Get(r, gameplay.Key(13005, 137015)) != 10+rounds {
			t.Fatalf("concurrent purchase mismatch for %s", s.Account)
		}
	}
}
