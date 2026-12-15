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

func TestEgyptPyramidMySQLConcurrentBuildClaimRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("egypt-pyramid-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptPyramidRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}

	if _, err := stores[0].Transaction(account, initial, func(r *storage.Role) error { r.Set(Key(7113, 1), 4); r.Set(Key(13005, 110206), 1); return nil }); err != nil {
		t.Fatal(err)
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
	race(func(r *storage.Role) error { return e.BuildEgyptPyramid(r, 1, 1) }, true)
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(7113, 1)) != 5 || Get(r, Key(13005, 110206)) != 0 || Get(r, Key(6005, 110206)) != 1 {
		t.Fatal("concurrent build overspent stones or created blocks")
	}
	race(func(r *storage.Role) error { _, err := e.ClaimEgyptPyramidAward(r, []int64{1}); return err }, false)
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 10 || Get(r, Key(8113, 1)) == 0 {
		t.Fatal("concurrent chest duplicated award")
	}
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(3120, 4), true)
		r.Set(34113, (e.Sec()+28800)/86400-8)
		r.Set(Key(13005, 110206), 100)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.AutoBuildEgyptPyramid(r); err != nil {
			return err
		}
		return errors.New("pyramid build awards blessing commit abort")
	}); err == nil || IsRefusal(err) {
		t.Fatal("automatic build did not reach abort", err)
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
		t.Fatal("pyramid abort/reopen changed stones blocks rewards or blessings")
	}
	if _, err = reopened.Transaction(account, initial, func(r *storage.Role) error { _, err := e.AutoBuildEgyptPyramid(r); return err }); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110206)) != 0 || e.egyptPyramidTotal(r) != 105 || Get(r, 43113) <= 0 {
		t.Fatal("automatic build could not resume after reopen")
	}

}
