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

func TestChaosJourneyProgressDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	phaseStart, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(phaseStart+2*86400, 0) }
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
	account := fmt.Sprintf("chaos-progress-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 101000), 2)
		r.Set(Key(13005, 176052), 12)
		return r
	}
	tx := func(s *storage.Store, f func(*storage.Role) error) error {
		_, err := s.TransactionMany(map[string]func() *storage.Role{account: maker}, func(rs map[string]*storage.Role) error { return f(rs[account]) })
		return err
	}
	if err := tx(a, func(r *storage.Role) error { _, er := e.ChaosJourneyExplore(r, "enter", 818, 0, 0, 0); return er }); err != nil {
		t.Fatal(err)
	}
	move := func(s *storage.Store, abort bool) error {
		return tx(s, func(r *storage.Role) error {
			_, er := e.ChaosJourneyProgress(r, "goRegion", 818, 2, true)
			if er == nil && abort {
				return errors.New("rollback")
			}
			return er
		})
	}
	if err := move(a, true); err == nil {
		t.Fatal("missing rollback")
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := move(s, false); er == nil {
				won.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatal("duplicate travel", won.Load())
	}
	if er := tx(a, func(r *storage.Role) error {
		_, er := e.ChaosJourneyProgress(r, "goRegion", 818, 3, false)
		if !IsRefusal(er) {
			t.Fatal("unearned travel", er)
		}
		for i := 0; i < 2; i++ {
			if _, er = e.ChaosJourneyExplore(r, "explore", 818, 1, 0, 0); er != nil {
				return er
			}
			if _, er = e.ChaosJourneyExplore(r, "executeEvent", 818, 0, 0, 1); er != nil {
				return er
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	if er := tx(c, func(r *storage.Role) error {
		s, er := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
		if er != nil {
			return er
		}
		// Region travel costs one jade; the catalog's cave reward is real inventory.
		prize := specialActivities.ChaosCaves[2]
		jade := int64(1)
		if prize.Item == 101000 {
			jade += 2 * prize.Count
		}
		if s.Region != 2 || len(s.Logs) != 2 || s.Logs[0].Event != 2 || Get(r, Key(13005, 101000)) != jade {
			t.Fatalf("durability %+v", s)
		}
		v, er := e.ChaosJourneyProgress(r, "logPersonal", 818, 0, false)
		if er != nil {
			return er
		}
		if len(v.(map[string]any)["itemList"].([]ChaosJourneyExploreLog)) != 2 {
			t.Fatal(v)
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
