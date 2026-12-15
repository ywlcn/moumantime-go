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

func TestChaosJourneyComposeDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	account := fmt.Sprintf("chaos-compose-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8022), 1)
		for id := int64(176075); id <= 176080; id++ {
			r.Set(Key(13005, id), 1)
		}
		r.Set(Key(13005, 101000), 0)
		return r
	}
	tx := func(s *storage.Store, f func(*storage.Role) error) error {
		_, er := s.TransactionMany(map[string]func() *storage.Role{account: maker}, func(rs map[string]*storage.Role) error { return f(rs[account]) })
		return er
	}
	if er := tx(a, func(r *storage.Role) error {
		if _, er := e.ChaosJourneyCompose(r, 818); er != nil {
			return er
		}
		return errors.New("abort grant")
	}); er == nil {
		t.Fatal("rollback missing")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			er := tx(s, func(r *storage.Role) error { _, er := e.ChaosJourneyCompose(r, 818); return er })
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("double spend", wins.Load())
	}
	c := open()
	defer c.Close()
	if er := tx(c, func(r *storage.Role) error {
		for id := int64(176075); id <= 176080; id++ {
			if Get(r, Key(13005, id)) != 0 {
				t.Fatal("fragment not spent", id)
			}
			r.Set(Key(13005, id), 9)
		}
		if Get(r, Key(13005, 101000)) != 1 || Get(r, 15326) != 1 || Get(r, 3326) != 1 {
			t.Fatal("reopen state")
		}
		for i := 0; i < 9; i++ {
			v, er := e.ChaosJourneyCompose(r, 818)
			if er != nil {
				return er
			}
			if (i == 8) != v.(map[string]any)["bigReward"].(bool) {
				t.Fatal("tenth guarantee")
			}
		}
		if Get(r, Key(13005, 101000)) != 19 || Get(r, 3326) != 0 || Get(r, 15326) != 10 {
			t.Fatal("guarantee assets")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(c, func(r *storage.Role) error {
		for id := int64(176075); id <= 176080; id++ {
			r.Set(Key(13005, id), 1)
		}
		v, er := e.ChaosJourneyCompose(r, 818)
		if er != nil {
			return er
		}
		if v.(map[string]any)["bigReward"].(bool) || Get(r, 15326) != 1 {
			t.Fatal("new period")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
func TestChaosJourneyComposeRejectNoMutation(t *testing.T) {
	e := teamPveTestEngine(t)
	r := teamPveTestRole(t, e, 9191, "compose-reject")
	r.Set(Key(2004, 8022), 1)
	for id := int64(176075); id < 176080; id++ {
		r.Set(Key(13005, id), 1)
	}
	before, _ := r.Snapshot()
	if _, er := e.ChaosJourneyCompose(r, 818); !IsRefusal(er) {
		t.Fatal(er)
	}
	after, _ := r.Snapshot()
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatal("partial spend")
	}
	if _, er := e.ChaosJourneyCompose(r, 817); !IsRefusal(er) {
		t.Fatal("wrong activity")
	}
}
