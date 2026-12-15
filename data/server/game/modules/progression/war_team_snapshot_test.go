package progression

import (
	"encoding/base64"
	"encoding/json"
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

func TestWarSummonNativeTeamSnapshotConcurrent(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			st, er = storage.OpenConfig(p)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("stage2-a-war-team-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(3061, now.Unix()-86400)
		r.Set(gameplay.Key(2004, 5006), true)
		r.Set(gameplay.Key(2021, 1), 101)
		for k := int64(2); k <= 4; k++ {
			r.Set(gameplay.Key(2021, k), 0)
		}
		if er := e.WarFoundationSync(r); er != nil {
			return er
		}
		r.Set(76041, 1000)
		r.Set(79041, 0)
		r.Set(77041, now.Unix())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wires := map[string]string{}
	save := func(k string, v any) {
		t.Helper()
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("initial", snap)
	save("initialTeams", e.WarCompleteHomeTeams(r, nil))
	mk := func(st *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
		m.registerWarMass(reg, account+"-unused-world")
		return reg
	}
	ra, rb := mk(a), mk(b)
	var wg sync.WaitGroup
	var ok, refused atomic.Int64
	var mu sync.Mutex
	var success message.Result
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: int64(i + 1), Module: "war", Operation: "summon", Data: map[string]any{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}}})
			if er != nil {
				t.Error(er)
				return
			}
			if out.Response.Code != nil {
				refused.Add(1)
				for _, p := range out.Pushes {
					if p.OpCode == 80090101 {
						t.Error("refusal emitted team update")
					}
				}
				return
			}
			ok.Add(1)
			mu.Lock()
			success = out
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	if ok.Load() != 1 || refused.Load() != 15 {
		t.Fatal(ok.Load(), refused.Load())
	}
	save("summon", success.Response)
	save("summonPushes", success.Pushes)
	count := 0
	for _, p := range success.Pushes {
		if p.OpCode == 80090101 {
			list := p.Data.([]any)
			if len(list) != 1 {
				t.Fatal("unrelated deployed team overwritten", list)
			}
			v := list[0].(map[string]any)
			if v["soldierCount"] != int64(1000) || v["soldierType"] != int64(1) {
				t.Fatal(v)
			}
			count++
		}
	}
	if count != 1 {
		t.Fatal("missing native team push", success.Pushes)
	}
	c := open()
	defer c.Close()
	after, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(after, 190041) != 1000 || gameplay.Get(after, 76041)+gameplay.Get(after, 79041) != 0 {
		t.Fatal("persistent reserve debit", gameplay.Get(after, 190041), gameplay.Get(after, 76041), gameplay.Get(after, 79041))
	}
	if p := os.Getenv("WAR_TEAM_WIRE_OUT"); p != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
