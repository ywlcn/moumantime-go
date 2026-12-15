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

func TestChaosRecoveryDurable(t *testing.T) {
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
	account := fmt.Sprintf("chaos-recovery-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(13005, 176052), 28)
		return r
	}
	tx := func(s *storage.Store, abort bool) error {
		_, err := s.Transaction(account, maker, func(r *storage.Role) error {
			if err := e.ChaosJourneyRecoverItem(r); err != nil {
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
		if Get(r, Key(13005, 176052)) != want {
			t.Fatal("count", Get(r, Key(13005, 176052)), want)
		}
		if Get(r, Key(13005, 176050)) != 0 || r.Data[chaosJourneyStateKey] != nil {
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
		if err := e.ChaosJourneyRecoverItem(r); err != nil {
			return err
		}
		return Spend(r, 176052, 1)
	})
	must(err)
	must(tx(c, false))
	check(c, 29)
	now += 900
	must(tx(c, false))
	check(a, 30)
	// Existing legitimate public anchor migrates, missing anchor does not backfill.
	r := maker()
	r.Set(Key(4005, 176052), now-900)
	must(e.ChaosJourneyRecoverItem(r))
	if Get(r, Key(13005, 176052)) != 29 {
		t.Fatal("migration")
	}
	r.Set(Key(4005, 176052), 1)
	must(e.ChaosJourneyRecoverItem(r))
	if Get(r, Key(13005, 176052)) != 29 {
		t.Fatal("private anchor bypass")
	}
	r = maker()
	r.Set(Key(2004, 8022), 0)
	if !IsRefusal(e.ChaosJourneyRecoverItem(r)) {
		t.Fatal("locked")
	}
	r = maker()
	r.Set(Key(13005, 176052), 35)
	must(e.ChaosJourneyRecoverItem(r))
	if Get(r, Key(13005, 176052)) != 35 {
		t.Fatal("overcap removed")
	}
	r = maker()
	r.Set(Key(4005, 176052), now+900)
	must(e.ChaosJourneyRecoverItem(r))
	if Get(r, Key(13005, 176052)) != 28 {
		t.Fatal("future anchor")
	}
}
