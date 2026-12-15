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

func TestEgyptMissionAutoMySQLConcurrentTrialClearRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("egypt-auto-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptMissionRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		s := stores[i%2]
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Transaction(account, initial, e.TryEgyptAutoFight); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1096, 8)) != e.Sec()+86400 || Get(r, 20120) == 0 {
		t.Fatal("trial race")
	}
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		r.Set(21120, 4)
		r.Set(Key(22120, 5), 60)
		r.Set(Key(23120, 122002), 20000)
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
		if err := e.ClearEgyptAutoRecord(r); err != nil {
			return err
		}
		return errors.New("automatic record commit abort")
	}); err == nil || IsRefusal(err) {
		t.Fatal("clear did not reach abort", err)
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
		t.Fatal("clear rollback/reopen changed records or trial")
	}
	if _, err = reopened.Transaction(account, initial, e.ClearEgyptAutoRecord); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 21120) != 0 || Get(r, Key(22120, 5)) != 0 || Get(r, Key(23120, 122002)) != 0 || Get(r, Key(1096, 8)) != e.Sec()+86400 {
		t.Fatal("clear failed or consumed trial")
	}
}
