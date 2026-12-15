package progression

import (
	"fmt"
	"os"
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

func TestMusterArmyRecoveryRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	s := open()
	defer s.Close()
	b := s
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("stage2-a-muster-recover-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, maker, func(r *storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	registries := []*message.Registry{}
	for _, store := range []*storage.Store{s, b} {
		reg := message.NewRegistry()
		(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerConsumables(reg)
		registries = append(registries, reg)
	}
	call := func(reg *message.Registry, seq int64, tid any, want bool) {
		t.Helper()
		out, er := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: seq, Module: "item", Operation: "recoverItem", Data: map[string]any{"tid": tid}})
		if er != nil || (out.Response.Code == nil) != want {
			t.Errorf("recover tid=%v want=%v: %+v %v", tid, want, out.Response, er)
		}
	}
	call(registries[0], 1, int64(135002), false)
	_, err = s.Transaction(account, maker, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5022), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(registries[0], 2, int64(135002), false)
	r, err = s.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 135002)) != 0 {
		t.Fatal("recovery initialized energy")
	}
	_, err = s.Transaction(account, maker, func(r *storage.Role) error {
		if _, er := e.MusterArmy(r, "enter", nil, nil); er != nil {
			return er
		}
		return gameplay.Spend(r, 135002, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int64) {
		t.Helper()
		r, er := s.LoadOrCreate(account, maker)
		if er != nil {
			t.Fatal(er)
		}
		if got := gameplay.Get(r, gameplay.Key(13005, 135002)); got != want {
			t.Fatalf("energy=%d want=%d", got, want)
		}
		if gameplay.Get(r, gameplay.Key(13005, 135003)) != 0 {
			t.Fatal("recovery granted quest reward")
		}
	}
	now = now.Add(299 * time.Second)
	call(registries[0], 3, int64(135002), true)
	check(110)
	now = now.Add(time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); call(registries[i%2], int64(10+i), int64(135002), true) }(i)
	}
	wg.Wait()
	check(111)
	call(registries[0], 40, int64(135002), true)
	check(111)
	call(registries[0], 41, int64(999), false)
	call(registries[0], 42, "135002", false)
	now = now.Add(3000 * time.Second)
	call(registries[0], 43, int64(135002), true)
	check(120)
	now = now.Add(7 * 24 * time.Hour)
	call(registries[0], 44, int64(135002), false)
	check(120)
	c := open()
	defer c.Close()
	saved, er := c.LoadOrCreate(account, maker)
	if er != nil || gameplay.Get(saved, gameplay.Key(13005, 135002)) != 120 {
		t.Fatal("reopen recovery", er)
	}
}
