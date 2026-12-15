package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyExploreDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	phaseStart, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(phaseStart+2*86400, 0) }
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
	account := fmt.Sprintf("chaos-explore-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 176052), 2)
		r.Set(Key(13005, 101000), 0)
		return r
	}
	run := func(s *storage.Store, op string, count, energy int64, abort bool) error {
		_, er := s.TransactionMany(map[string]func() *storage.Role{account: maker}, func(rs map[string]*storage.Role) error {
			_, err := e.ChaosJourneyExplore(rs[account], op, 818, count, 0, energy)
			if err == nil && abort {
				return errors.New("rollback injection")
			}
			return err
		})
		return er
	}
	if er := run(a, "explore", 1, 0, false); !IsRefusal(er) {
		t.Fatal("explore before entry", er)
	}
	if er := run(a, "enter", 0, 0, false); er != nil {
		t.Fatal(er)
	}
	if er := run(a, "explore", 2, 0, false); !IsRefusal(er) {
		t.Fatal("unsupported multiplier", er)
	}
	if er := run(a, "explore", 1, 0, true); er == nil {
		t.Fatal("abort missing")
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := run(s, "explore", 1, 0, false); er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("duplicate discoveries", successes.Load())
	}
	if er := run(a, "executeEvent", 0, 1, true); er == nil {
		t.Fatal("claim rollback missing")
	}
	successes.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := run(s, "executeEvent", 0, 1, false); er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("duplicate claims", successes.Load())
	}
	if er := run(a, "leave", 0, 0, false); er != nil {
		t.Fatal(er)
	}
	if er := run(a, "explore", 1, 0, false); !IsRefusal(er) {
		t.Fatal("left session allowed explore", er)
	}
	// A separate reopened store must recover both the asset and private receipt.
	c := open()
	defer c.Close()
	_, er := c.TransactionMany(map[string]func() *storage.Role{account: maker}, func(rs map[string]*storage.Role) error {
		r := rs[account]
		s, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
		if err != nil {
			return err
		}
		if Get(r, Key(13005, 176052)) != 1 || Get(r, Key(13005, 101000)) != 1 || s.Score != 1 || s.Event != nil || s.Entered {
			t.Fatalf("durability mismatch %+v", s)
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
}

func TestChaosJourneyExploreRefusalPeriod(t *testing.T) {
	e := teamPveTestEngine(t)
	phaseStart, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(phaseStart+2*86400, 0) }
	r := teamPveTestRole(t, e, 905, "chaos-boundary")
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(2004, 8022), 0)
	if _, err := e.ChaosJourneyExplore(r, "enter", 818, 0, 0, 0); !IsRefusal(err) {
		t.Fatal("locked", err)
	}
	r.Set(Key(2004, 8022), 1)
	if _, err := e.ChaosJourneyExplore(r, "enter", 819, 0, 0, 0); !IsRefusal(err) {
		t.Fatal("wrong activity", err)
	}
	if _, err := e.ChaosJourneyExplore(r, "enter", 818, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, 176052), 0)
	if _, err := e.ChaosJourneyExplore(r, "explore", 818, 1, 0, 0); !IsRefusal(err) {
		t.Fatal("energy shortage", err)
	}
	r.Set(Key(13005, 176052), 1)
	if _, err := e.ChaosJourneyExplore(r, "explore", 818, 1, 0, 0); err != nil {
		t.Fatal(err)
	}
	now := e.Now().Add(7 * 24 * time.Hour)
	e.Now = func() time.Time { return now }
	if _, err := e.ChaosJourneyExplore(r, "executeEvent", 818, 0, 0, 1); !IsRefusal(err) {
		t.Fatal("old period event", err)
	}
}
