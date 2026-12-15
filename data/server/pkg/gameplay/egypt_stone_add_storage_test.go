package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestEgyptStoneAddMySQLConcurrentUseRollbackAndReopen(t *testing.T) {
	e, _ := egyptTestEngine(t)
	var stores []*storage.Store
	dir := ""
	if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
		for i := 0; i < 2; i++ {
			s, err := storage.OpenConfig(file)
			if err != nil {
				t.Fatal(err)
			}
			stores = append(stores, s)
		}
	} else {
		dir = t.TempDir()
		s, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		stores = []*storage.Store{s, s}
	}
	defer stores[0].Close()
	if stores[0] != stores[1] {
		defer stores[1].Close()
	}
	account := fmt.Sprintf("egypt-stone-add-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptTestRole()
		for _, row := range e.Config.Tables["StoneConfig"] {
			r.Set(Key(5113, row.N("tid")), 1)
		}
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}

	race := func(fn func(*storage.Role) error, allowRefusal bool) {
		t.Helper()
		var wg sync.WaitGroup
		ch := make(chan error, 8)
		for i := 0; i < 8; i++ {
			s := stores[i%2]
			wg.Add(1)
			go func() { defer wg.Done(); _, err := s.Transaction(account, initial, fn); ch <- err }()
		}
		wg.Wait()
		close(ch)
		for err := range ch {
			if err != nil && (!allowRefusal || !IsRefusal(err)) {
				t.Fatal(err)
			}
		}
	}

	if _, err := stores[0].Transaction(account, initial, func(r *storage.Role) error { r.Set(Key(13005, 110271), 2); return nil }); err != nil {
		t.Fatal(err)
	}
	race(func(r *storage.Role) error { _, err := e.UseEgyptStoneAdd(r, 110271, 2, nil, nil); return err }, true)
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110271)) != 0 || Get(r, Key(6005, 110271)) != 2 {
		t.Fatal("concurrent acceleration overspent")
	}
	expected := Get(r, Key(13005, 110207))
	if expected <= 0 {
		t.Fatal("missing tribute")
	}
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error { r.Set(Key(13005, 110271), 2); return nil }); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.UseEgyptStoneAdd(r, 110271, 2, nil, nil); err != nil {
			return err
		}
		return errors.New("acceleration commit abort")
	}); err == nil || IsRefusal(err) {
		t.Fatal("acceleration did not reach abort", err)
	}
	var reopened *storage.Store
	if dir != "" {
		reopened, err = storage.New(dir)
	} else {
		reopened, err = storage.OpenConfig(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	}
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("acceleration abort/reopen lost inventory or added tribute")
	}
	if _, err = reopened.Transaction(account, initial, func(r *storage.Role) error { _, err := e.UseEgyptStoneAdd(r, 110271, 2, nil, nil); return err }); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110271)) != 0 || Get(r, Key(13005, 110207)) != expected*2 {
		t.Fatal("acceleration could not resume after reopen")
	}
}
