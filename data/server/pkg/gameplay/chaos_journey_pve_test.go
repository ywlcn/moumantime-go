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

func TestChaosJourneyPVEDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	phaseStart, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(phaseStart+2*86400, 0) }
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
		r.Set(Key(13005, 176052), 4)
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(run(a, "enter", 0, 0, false))
	for i := 0; i < 2; i++ {
		must(run(a, "explore", 1, 0, false))
		must(run(a, "executeEvent", 0, 1, false))
	}
	must(run(a, "explore", 1, 0, false))
	inspect := func(db *storage.Store, attack int64, hp bool) error {
		_, err := db.TransactionMany(map[string]func() *storage.Role{account: maker}, func(rs map[string]*storage.Role) error {
			r := rs[account]
			s, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
			if err != nil {
				return err
			}
			if hp {
				if s.Event == nil || s.Event.ID != 101 || s.Event.AttackCount != attack {
					return fmt.Errorf("PVE progress lost")
				}
			} else if s.Event != nil || s.Score != 3 || len(s.Logs) != 3 || s.Logs[2].BuffID != 101000 || Get(r, Key(13005, 101000)) != 3 {
				return fmt.Errorf("PVE award duplicated/lost")
			}
			if Get(r, Key(13005, 176052)) != 1 {
				return fmt.Errorf("PVE extra energy debit")
			}
			return nil
		})
		return err
	}
	must(inspect(a, 0, true))
	if err := run(a, "executeEvent", 0, 1, true); err == nil || IsRefusal(err) {
		t.Fatal("PVE rollback did not attack", err)
	}
	must(inspect(b, 0, true))
	for round := int64(0); round < 3; round++ {
		var wins atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				db := a
				if i%2 != 0 {
					db = b
				}
				err := run(db, "executeEvent", 0, 1, false)
				if err == nil {
					wins.Add(1)
				} else if !IsRefusal(err) {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatalf("round %d duplicate attacks %d", round, wins.Load())
		}
		must(inspect(b, round+1, round < 2))
		now++
	}
	c := open()
	defer c.Close()
	must(inspect(c, 3, false))
	if err := run(c, "executeEvent", 0, 1, false); !IsRefusal(err) {
		t.Fatal("PVE replay", err)
	}
}
