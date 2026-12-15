package game_test

import (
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
)

func TestPowerGuideGatesOnceAndReload(t *testing.T) {
	dir := t.TempDir()
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	open := func() *storage.Store {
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
	s := open()
	defer s.Close()
	b := s
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("power-guide-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	regB := game.New(&message.Context{Store: b, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(module, op string, data any) (message.Result, error) {
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
	}
	check := func(data any, want bool) {
		t.Helper()
		out, err := call("powerGuide", "gainAward", data)
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	request := func(id int64) any { return map[string]any{"tid": id} }
	for _, data := range []any{nil, map[string]any{}, request(-1), request(3), map[string]any{"tid": 2.5}, map[string]any{"tid": 2, "reward": 999}} {
		check(data, false)
	}
	for _, id := range []int64{1, 4, 5, 6} {
		check(request(id), false)
	}
	before := gameplay.Get(r, gameplay.Key(13005, 110022))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			target := reg
			if i%2 != 0 {
				target = regB
			}
			out, err := target.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "powerGuide", Operation: "gainAward", Data: request(2)})
			if err != nil || out.Response.Code != nil {
				t.Errorf("claim: %v %v", out.Response.Code, err)
			}
		}()
	}
	wg.Wait()
	p, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(13005, 110022)) != before+10 || gameplay.Get(p, gameplay.Key(1133, 2)) != 1 {
		t.Fatal("concurrent reward not exactly once")
	}
	out, err := call("role", "updateDt", []any{gameplay.Key(1133, 2), 0})
	if err != nil || out.Response.Code == nil {
		t.Fatal("claim flag client writable")
	}
	_, err = s.Transaction(account, initial, func(p *storage.Role) error {
		for _, id := range []int64{9, 970, 5005} {
			p.Set(gameplay.Key(2004, id), 1)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{4, 5, 6} {
		check(request(id), true)
		check(request(id), true)
	}
	c := open()
	defer c.Close()
	p, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(13005, 110022)) != before+10 {
		t.Fatal("resource guide award mismatch")
	}
	for _, id := range []int64{2, 4, 5, 6} {
		if gameplay.Get(p, gameplay.Key(1133, id)) != 1 {
			t.Fatal("claim lost on reopen")
		}
	}
	for _, id := range []int64{110130, 110240, 110134} {
		if gameplay.Get(p, gameplay.Key(13005, id)) != 1 {
			t.Fatalf("reward %d missing/duplicated", id)
		}
	}
}
