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

func TestJoyLifeGuideEntryDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("joy-guide-entry-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 4321, Account: acc, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		r.Set(18180, true)
		return r
	}
	call := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(acc, maker, func(r *storage.Role) error {
			for _, id := range []int64{7200, 7201} {
				if er := e.Guide(r, id); er != nil {
					return er
				}
			}
			if abort {
				return errors.New("forced")
			}
			return nil
		})
		return er
	}
	if er := call(a, false); !IsRefusal(er) {
		t.Fatal("raw flag bypass", er)
	}
	_, err = a.Transaction(acc, maker, func(r *storage.Role) error {
		if _, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814); er != nil {
			return er
		}
		return e.JoyLifeUISetting(r, 18180, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := call(a, true); er == nil || IsRefusal(er) {
		t.Fatal("rollback", er)
	}
	r, _ := a.LoadOrCreate(acc, maker)
	if Get(r, Key(11010, 7200)) != 0 {
		t.Fatal("rollback leaked")
	}
	errs := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- call(s, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, maker)
	if err != nil || Get(r, Key(11010, 7200)) != 1 || Get(r, Key(11010, 7201)) != 1 {
		t.Fatal("guide reopen", err)
	}
	v, err := e.JoyLifeGuideEntry(r)
	if err != nil || v != 1 {
		t.Fatal(v, err)
	}
	now = now.Add(7 * 24 * time.Hour)
	v, err = e.JoyLifeGuideEntry(r)
	if err != nil || v != 0 {
		t.Fatal("cross-period eligibility", v, err)
	}
	if er := e.Guide(r, 7200); er != nil {
		t.Fatal("historical guide replay", er)
	}
}
