package role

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

func TestWarSettingsRegisteredConcurrentRollbackReopen(t *testing.T) {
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
	acc := fmt.Sprintf("war-settings-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(acc) }
	box, red := gameplay.Key(4041, 110299), gameplay.Key(80041, 123)
	actor, err := a.Transaction(acc, init, func(r *storage.Role) error {
		r.Set(3061, now.Unix()-8*86400)
		r.Set(gameplay.Key(2004, 5006), true)
		r.Set(9041, 1)
		r.Set(box, 3)
		r.Set(red, true)
		return e.WarFoundationSync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).RegisterHandlers(reg)
		return reg
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, args ...any) bool {
		out, er := reg.Dispatch(&message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: args})
		if er != nil {
			t.Error(er)
			return false
		}
		return out.Response.Code == nil
	}
	// The first pair mutates the private transaction copy; the later scalar fails.
	if call(ra, int64(9041), int64(2), int64(109041), int64(2)) {
		t.Fatal("mixed illegal batch accepted")
	}
	r, err := a.Transaction(acc, init, func(r *storage.Role) error { return nil })
	if err != nil || gameplay.Get(r, 9041) != 1 {
		t.Fatal("partial group acknowledgement committed", err)
	}
	for _, args := range [][]any{{int64(9041), true}, {int64(9041), int64(3)}, {int64(63041), int64(2)}, {gameplay.Key(90041, 1), int64(9999)}, {box, int64(4)}, {gameplay.Key(4041, 999999), int64(0)}, {red, true}} {
		if call(ra, args...) {
			t.Fatalf("illegal settings accepted %v", args)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			if !call(reg, "9041", int64(2), box, int64(0), red, false) {
				t.Error("valid native reset rejected")
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err = c.Transaction(acc, init, func(r *storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 9041) != 2 || gameplay.Get(r, 63041) != 2 || gameplay.Get(r, box) != 0 || gameplay.Get(r, red) != 0 || gameplay.Get(r, gameplay.Key(90041, 1)) != 0 {
		t.Fatal("reopened settings/state mismatch")
	}
}
