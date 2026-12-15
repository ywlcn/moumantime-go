package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWonderlandRecoveryDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	account := fmt.Sprintf("wonder-recovery-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(13005, 170120), 28)
		return r
	}
	tx := func(s *storage.Store, abort bool) error {
		_, err := s.Transaction(account, maker, func(r *storage.Role) error {
			if err := e.WonderlandRecoverItem(r); err != nil {
				return err
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(s *storage.Store, want int64) {
		t.Helper()
		r, err := s.LoadOrCreate(account, maker)
		must(err)
		if Get(r, Key(13005, 170120)) != want {
			t.Fatal("count", Get(r, Key(13005, 170120)), want)
		}
		if Get(r, Key(13005, 170121)) != 0 || r.Data[wonderUserKey] != nil {
			t.Fatal("unrelated activity mutation")
		}
	}
	must(tx(a, false))
	check(a, 28)
	now += 899
	must(tx(a, false))
	check(a, 28)
	now++
	if tx(a, true) == nil {
		t.Fatal("rollback failed")
	}
	check(a, 28)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- tx(s, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(err)
	}
	c := open()
	defer c.Close()
	check(c, 29)
	now += 90000
	must(tx(c, false))
	check(a, 30)
	// Full stock cannot bank elapsed cycles and refill immediately after spending.
	now += 90000
	_, err := a.Transaction(account, maker, func(r *storage.Role) error {
		if err := e.WonderlandRecoverItem(r); err != nil {
			return err
		}
		return Spend(r, 170120, 1)
	})
	must(err)
	must(tx(c, false))
	check(c, 29)
	now += 900
	must(tx(c, false))
	check(a, 30)
	// Existing legitimate public anchor migrates, missing anchor does not backfill.
	r := maker()
	r.Set(Key(4005, 170120), now-900)
	must(e.WonderlandRecoverItem(r))
	if Get(r, Key(13005, 170120)) != 29 {
		t.Fatal("migration")
	}
	r.Set(Key(4005, 170120), 1)
	must(e.WonderlandRecoverItem(r))
	if Get(r, Key(13005, 170120)) != 29 {
		t.Fatal("private anchor bypass")
	}
	r = maker()
	r.Set(Key(2004, 6160), 0)
	if !IsRefusal(e.WonderlandRecoverItem(r)) {
		t.Fatal("locked")
	}
	r = maker()
	r.Set(Key(13005, 170120), 35)
	must(e.WonderlandRecoverItem(r))
	if Get(r, Key(13005, 170120)) != 35 {
		t.Fatal("overcap removed")
	}
	r = maker()
	r.Set(Key(4005, 170120), now+900)
	must(e.WonderlandRecoverItem(r))
	if Get(r, Key(13005, 170120)) != 28 {
		t.Fatal("future anchor")
	}
}

func TestWonderlandRecoveryInventoryBoundary(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{ID: 32002, Account: "wonder-recovery-boundary", Attributes: map[string]any{}}
	r.Set(Key(2004, 6160), 1)
	if err := e.WonderlandRecoverItem(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 170120)) != 0 || Get(r, Key(4005, 170120)) != e.Sec() {
		t.Fatal("fresh account must start clock without filling")
	}
	if err := e.Grant(r, NewAward(), 126001, 1); !IsRefusal(err) {
		t.Fatal("unverified type5 granted", err)
	}
	if err := e.Grant(r, NewAward(), 170120, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 170120)) != 1 || Get(r, Key(2005, 170120)) != 1 {
		t.Fatal("energy inventory/cumulative grant mismatch")
	}
}
