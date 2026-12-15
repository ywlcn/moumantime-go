package progression

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInventFoundationAtomicExpandAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("invent-foundation-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6400), true)
		r.Set(gameplay.Key(13005, 101000), 100)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	reg := func(store *storage.Store) *message.Registry {
		r := message.NewRegistry()
		(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerInventFoundation(r)
		return r
	}
	ra, rb := reg(a), reg(b)
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 39, Module: "invent", Operation: op, Data: data})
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
			out, err := call(r, "expandWarehouse", nil)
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
	if wins != 1 {
		t.Fatal("warehouse concurrent debit", wins)
	}
	load := func(store *storage.Store) *storage.Role {
		t.Helper()
		r, err := store.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if gameplay.Get(load(b), 6333) != 55 || gameplay.Get(load(a), gameplay.Key(13005, 101000)) != 0 {
		t.Fatal("warehouse commit lost")
	}
	pw := strings.Repeat("7", 6)
	out, err := call(ra, "setPassword", map[string]any{"password": pw})
	if err != nil || out.Response.Code != nil || len(out.Pushes) == 0 || out.Pushes[len(out.Pushes)-1].OpCode != 612054 {
		t.Fatal("secondary password/snapshot response", out.Response.Code, err)
	}
	response, _ := json.Marshal(out)
	if strings.Contains(string(response), "passwordHash") || strings.Contains(string(response), pw) {
		t.Fatal("secondary credential leaked in response")
	}
	before, _ := json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if er := e.InventPassword(r, "startForceReset", "", "", false); er != nil {
			return er
		}
		return errors.New("injected secondary reset abort")
	})
	after, _ := json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("secondary reset rollback leaked", err)
	}
	reopened := open()
	defer reopened.Close()
	if gameplay.Get(load(reopened), 6333) != 55 || gameplay.Get(load(reopened), 21333) != 1 {
		t.Fatal("warehouse/password lost on reopen")
	}
}
