package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSixCampPeakPlacementConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	account := fmt.Sprintf("peak-guide-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return &storage.Role{Account: account, ID: 2201, Attributes: map[string]any{}} }
	period, _, _ := e.activityPeriod()
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(Key(2004, 1034), 1)
		if er := e.SixCampPeakPlacementAck(r, Key(51147, period*1000+1), 1); !IsRefusal(er) {
			return fmt.Errorf("unexposed ack accepted")
		}
		return e.sixCampPeakPlacementOffer(r, 101)
	})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(s *storage.Store, v int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			if er := e.SixCampPeakPlacementAck(r, Key(51147, period*1000+1), v); er != nil {
				return er
			}
			if abort {
				return errors.New("rollback guide")
			}
			return nil
		})
		return er
	}
	if apply(a, 1, true) == nil {
		t.Fatal("rollback not triggered")
	}
	r, _ := b.LoadOrCreate(account, maker)
	m, _ := e.sixCampPeakPlacement(r)
	if m.Shown {
		t.Fatal("rollback leaked guide")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := apply(s, 1, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if er := apply(a, 0, false); er != nil {
		t.Fatal(er)
	}
	if er := apply(a, 2, false); !IsRefusal(er) {
		t.Fatal("invalid ack accepted")
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(account, maker)
	m, _ = e.sixCampPeakPlacement(r)
	if !m.Shown || Get(r, Key(51147, period*1000+1)) != 0 {
		t.Fatal("reopen guide/isolation", m)
	}
	now = time.Unix(period+144*3600, 0)
	if er := apply(a, 1, false); !IsRefusal(er) {
		t.Fatal("preparation accepted")
	}
	now = time.Unix(period+7*86400+30*3600, 0)
	if er := apply(a, 1, false); !IsRefusal(er) {
		t.Fatal("next week stale entry accepted")
	}
}
