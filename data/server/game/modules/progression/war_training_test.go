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

func TestWarTrainingCandidateRealDBConcurrentCostAndReopen(t *testing.T) {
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
	acc := fmt.Sprintf("war-training-%d", time.Now().UnixNano())
	cost, err := e.CurveValue(cfg.Constants.N("WAR_SOLDIER_LV_UP_COST"), 1)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(3061, e.Sec()-8*86400)
		r.Set(gameplay.Key(2004, 5006), true)
		r.Set(62041, 1)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(59041, 1), 1)
		r.Set(gameplay.Key(13005, 110365), cost)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	frames := map[string]string{}
	save := func(key string, value any) {
		raw, er := msgpack.Marshal(value)
		if er != nil {
			t.Fatal(er)
		}
		frames[key] = base64.StdEncoding.EncodeToString(raw)
	}
	contexts := map[*storage.Store]*message.Context{}
	mk := func(s *storage.Store) *message.Registry {
		r := message.NewRegistry()
		ctx := contexts[s]
		if ctx == nil {
			ctx = &message.Context{Store: s, Engine: e, Initialize: user.Initial}
			contexts[s] = ctx
		}
		m := &Module{Context: ctx}
		m.registerWarTraining(r)
		return r
	}
	ra, rb := mk(a), mk(b)
	session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	initial, err := actor.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("initial", initial)
	// An aborted transaction after the actual debit and level change must not leak.
	_, err = a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		if _, er := e.WarTraining(r, "soldierLvUp", 1, false); er != nil {
			return er
		}
		return errors.New("injected war training abort")
	})
	if err == nil {
		t.Fatal("abort committed")
	}
	rolled, err := b.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(rolled, gameplay.Key(59041, 1)) != 1 || gameplay.Get(rolled, gameplay.Key(13005, 110365)) != cost {
		t.Fatal("rollback leaked", err)
	}
	call := func(r *message.Registry, fast any) message.Result {
		out, er := r.Dispatch(session, proto.Request{Sequence: 1, Module: "war", Operation: "soldierLvUp", Data: map[string]any{"soldierType": int64(1), "fast": fast}})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	if call(ra, "true").Response.Code == nil {
		t.Fatal("invalid fast accepted")
	}
	var n atomic.Int64
	var wg sync.WaitGroup
	var successful message.Result
	var successMu sync.Mutex
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out := call(reg, false)
			if out.Response.Code == nil {
				successMu.Lock()
				successful = out
				successMu.Unlock()
				n.Add(1)
				if len(out.Response.Changed) == 0 {
					t.Error("no changed")
				}
			}
		}(i)
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal("wallet-funded upgrade count", n.Load())
	}
	save("upgrade", successful.Response)
	peerSession := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	peerContext := contexts[a]
	if n, _ := peerContext.PollChanges(peerSession); len(n) == 0 {
		peerContext = contexts[b]
	}
	peerSession.StateRevision = 0
	changed, err := peerContext.PollChanges(peerSession)
	if err != nil {
		t.Fatal(err)
	}
	save("peer", changed)
	c := open()
	defer c.Close()
	if call(mk(c), false).Response.Code == nil {
		t.Fatal("reopened insufficient wallet accepted")
	}
	saved, err := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(saved, gameplay.Key(59041, 1)) != 2 || gameplay.Get(saved, gameplay.Key(13005, 110365)) != 0 {
		t.Fatal("durable level/wallet", err)
	}
	final, err := saved.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("reopen", final)
	carry := func(data any) message.Result {
		out, er := ra.Dispatch(session, proto.Request{Sequence: 2, Module: "war", Operation: "trainLvUp", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	if carry(map[string]any{"tid": int64(1), "extra": true}).Response.Code == nil {
		t.Fatal("extra field accepted")
	}
	if carry(map[string]any{"tid": int64(1)}).Response.Code == nil {
		t.Fatal("no giant power accepted")
	}
	// Actual owned giants drive power through Sync; never inject 55099 or 62099.
	_, err = a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		for _, giant := range cfg.Tables["Giant"] {
			if giant.N("soldier_type") == 1 {
				r.Set(gameplay.Key(1022, giant.N("tid")), true)
				r.Set(gameplay.Key(2022, giant.N("tid")), 100)
			}
		}
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	carryResult := carry(map[string]any{"tid": int64(1)})
	if carryResult.Response.Code != nil {
		t.Fatal("actual same-type giants refused", carryResult.Response)
	}
	save("carry", carryResult.Response)
	last, err := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(last, gameplay.Key(51041, 1)) != 2 || gameplay.Get(last, gameplay.Key(37041, 1)) != 2000 || gameplay.Get(last, gameplay.Key(90041, 1)) != 0 {
		t.Fatal("carry advance state", err)
	}
	if p := os.Getenv("SHIGUANG_WAR_TRAINING_WIRE"); p != "" {
		raw, er := json.MarshalIndent(frames, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
