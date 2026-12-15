package progression

import (
	"errors"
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

func TestHolyProtocolConcurrentRollbackAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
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
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	reg := func(store *storage.Store) *message.Registry {
		r := message.NewRegistry()
		(&Module{Context: &message.Context{Store: store, Initialize: user.Initial, Engine: e}}).registerPetHoly(r)
		return r
	}
	ra, rb := reg(a), reg(b)
	account := fmt.Sprintf("holy-test-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	seed := func(fn func(*storage.Role)) {
		t.Helper()
		if _, err := a.Transaction(account, initial, func(r *storage.Role) error { fn(r); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	load := func(store *storage.Store) *storage.Role {
		t.Helper()
		r, err := store.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	seed(func(r *storage.Role) { r.Set(gameplay.Key(2004, 970), 1); r.Set(gameplay.Key(13005, 170132), 10) })
	session := &message.Session{Account: account, RoleID: load(a).ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "pet", Operation: op, Data: data})
	}
	data := map[string]any{"tid": int64(115034)}
	for _, bad := range []any{nil, map[string]any{}, map[string]any{"tid": 115034.5}, map[string]any{"tid": int64(115034), "extra": 1}} {
		out, err := call(ra, "starUpHoly", bad)
		if err != nil || out.Response.Code == nil {
			t.Fatal("malformed request accepted", bad, err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ra
			if i%2 != 0 {
				r = rb
			}
			out, err := call(r, "starUpHoly", data)
			results <- err == nil && out.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for ok := range results {
		if ok {
			wins++
		}
	}
	if wins != 1 || gameplay.Get(load(a), gameplay.Key(48071, 115034)) != 1 || gameplay.Get(load(b), gameplay.Key(13005, 170132)) != 0 {
		t.Fatal("concurrent star debit", wins)
	}
	seed(func(r *storage.Role) { r.Set(gameplay.Key(13005, 170132), 10) })
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.UpgradeHolyPet(r, 115034); err != nil {
			return err
		}
		return errors.New("injected abort after star debit")
	})
	if err == nil || gameplay.Get(load(b), gameplay.Key(48071, 115034)) != 1 || gameplay.Get(load(b), gameplay.Key(13005, 170132)) != 10 {
		t.Fatal("rollback leaked", err)
	}
	reopen := open()
	defer reopen.Close()
	if gameplay.Get(load(reopen), gameplay.Key(48071, 115034)) != 1 {
		t.Fatal("reopen lost constellation")
	}
	// A business refusal must leave the session usable for a later legal request.
	out, err := call(ra, "unlockHoly", data)
	if err != nil || out.Response.Code == nil {
		t.Fatal("incomplete awakening accepted")
	}
	out, err = call(ra, "starUpHoly", data)
	if err != nil || out.Response.Code != nil {
		t.Fatal("refusal poisoned session", out.Response.Code, err)
	}
}
