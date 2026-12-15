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

func TestEgyptRiverDailyMySQLConcurrentClaimsRollbackAndReopen(t *testing.T) {
	e, now := egyptTestEngine(t)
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
	account := fmt.Sprintf("egypt-river-daily-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptRiverDailyRole(e)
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

	race(func(r *storage.Role) error { _, err := e.ClaimEgyptDailyGift(r, false); return err }, false)
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110271)) != 6 || Get(r, 15113) != 2 {
		t.Fatal("concurrent daily claim exceeded cap")
	}
	race(e.RefreshEgyptRiverGift, false)
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	gift, err := readPrivate[*egyptRiverGift](r, egyptRiverKey)
	if err != nil || gift == nil {
		t.Fatal("missing pending river", err)
	}
	beforeItem := Get(r, Key(13005, gift.Item))
	race(func(r *storage.Role) error { _, err := e.ClaimEgyptRiverGift(r); return err }, false)
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, gift.Item))-beforeItem != gift.Count || Get(r, 45113) != 0 {
		t.Fatal("concurrent river claim duplicated gift")
	}
	*now = now.Add(20 * time.Second)
	if _, err = stores[0].Transaction(account, initial, e.RefreshEgyptRiverGift); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if _, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.ClaimEgyptRiverGift(r); err != nil {
			return err
		}
		if _, err := e.UseEgyptStoneAdd(r, 110271, 6, nil, nil); err != nil {
			return err
		}
		return errors.New("river and daily item use commit abort")
	}); err == nil || IsRefusal(err) {
		t.Fatal("real grant/item-use did not reach abort", err)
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
		t.Fatal("daily/river rollback changed pending snapshot items or tribute")
	}
	if _, err = reopened.Transaction(account, initial, func(r *storage.Role) error { _, err := e.ClaimEgyptRiverGift(r); return err }); err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 45113) != 0 || Get(r, Key(13005, 110271)) != 6 || Get(r, 15113) != 2 {
		t.Fatal("pending river could not resume after reopen")
	}
}
