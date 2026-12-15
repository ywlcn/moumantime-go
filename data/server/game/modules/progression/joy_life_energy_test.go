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

func TestJoyLifeEnergyRegisteredConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("joy-energy-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(acc) }
	actor, err := a.Transaction(acc, init, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5150), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		reg := message.NewRegistry()
		m.registerJoyLifePractice(reg)
		m.registerJoyLifeEnergy(reg)
		return reg
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, op string, args any, id int64) proto.Response {
		r, er := reg.Dispatch(&message.Session{Account: acc, RoleID: id, Authenticated: true}, proto.Request{Sequence: 31, Module: "joyLife", Operation: op, Data: args})
		if er != nil {
			t.Error(er)
		}
		return r.Response
	}
	args := map[string]any{"activityId": int64(814)}
	energy := func(n int64) map[string]any { return map[string]any{"activityId": int64(814), "count": n} }
	initial := call(ra, "getUserDataForEnterActivity", args, actor.ID)
	if initial.Code != nil {
		t.Fatal(initial)
	}
	for _, bad := range []any{nil, energy(0), energy(-1), energy(1001), map[string]any{"activityId": 814, "count": 1.5}, map[string]any{"activityId": 813, "count": 1}, map[string]any{"activityId": 814, "count": 1, "extra": true}} {
		if call(ra, "energyUse", bad, actor.ID).Code == nil {
			t.Fatal("bad request accepted", bad)
		}
	}
	if call(ra, "energyUse", energy(1), actor.ID+1).Code == nil {
		t.Fatal("foreign role accepted")
	}
	abort := errors.New("rollback probe")
	_, err = a.Transaction(acc, init, func(r *storage.Role) error {
		if _, er := e.JoyLifeEnergyUse(r, 814, 2); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal("rollback not reached", err)
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	var mu sync.Mutex
	var winning proto.Response
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out := call(reg, "energyUse", energy(30), actor.ID)
			if out.Code == nil {
				wins.Add(1)
				mu.Lock()
				winning = out
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("expected one full energy spend", wins.Load())
	}
	data := winning.Data.(map[string]any)
	if data["practiceVal"] != int64(3000) || data["luckPoint"] != int64(30) {
		t.Fatal("wrong energy award", data)
	}
	now = now.Add(899 * time.Second)
	if call(ra, "energyUse", energy(1), actor.ID).Code == nil {
		t.Fatal("early energy recovery")
	}
	now = now.Add(time.Second)
	recovered := call(rb, "energyUse", energy(1), actor.ID)
	if recovered.Code != nil {
		t.Fatal("expected one recovered energy", recovered)
	}
	if call(ra, "energyUse", energy(1), actor.ID).Code == nil {
		t.Fatal("duplicate recovery")
	}
	now = now.Add(-time.Second)
	if call(ra, "energyUse", energy(1), actor.ID).Code == nil {
		t.Fatal("clock reversal recovery")
	}
	now = now.Add(time.Second)
	c := open()
	defer c.Close()
	reopen := call(mk(c), "getUserDataForEnterActivity", args, actor.ID)
	if reopen.Code != nil {
		t.Fatal(reopen)
	}
	ud := reopen.Data.(map[string]any)["userData"].(map[string]any)
	if ud["practiceVal"] != int64(3100) || ud["luckPoint"] != int64(31) {
		t.Fatal("reopen lost energy state", ud)
	}
	role, err := c.LoadOrCreate(acc, init)
	if err != nil || gameplay.Get(role, gameplay.Key(13005, 155011)) != 0 {
		t.Fatal("spent inventory not persisted", err)
	}
	if p := os.Getenv("SHIGUANG_JOY_LIFE_ENERGY_WIRE"); p != "" {
		w := map[string]string{}
		for k, v := range map[string]proto.Response{"initial": initial, "energy": winning, "recovered": recovered, "reopen": reopen} {
			raw, er := msgpack.Marshal(v)
			if er != nil {
				t.Fatal(er)
			}
			w[k] = base64.StdEncoding.EncodeToString(raw)
		}
		raw, er := json.MarshalIndent(w, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	next := call(mk(c), "getUserDataForEnterActivity", args, actor.ID)
	if next.Code != nil {
		t.Fatal(next)
	}
	ud = next.Data.(map[string]any)["userData"].(map[string]any)
	if ud["practiceVal"] != int64(0) || ud["luckPoint"] != int64(0) {
		t.Fatal("new week retained old private values", ud)
	}
	if call(mk(c), "energyUse", energy(30), actor.ID).Code != nil {
		t.Fatal("new week initialization missing")
	}
}
