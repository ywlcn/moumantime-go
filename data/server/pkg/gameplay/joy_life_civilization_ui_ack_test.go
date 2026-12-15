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

func TestJoyLifeCivilEntryAckDurability(t *testing.T) {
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
	acc := fmt.Sprintf("joy-act-ui-%d", time.Now().UnixNano())
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: 1234, Account: acc, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	call := func(s *storage.Store, id, v int64, abort bool) error {
		_, er := s.Transaction(acc, makeRole, func(r *storage.Role) error {
			if er := e.JoyLifeUISetting(r, id, v); er != nil {
				return er
			}
			if abort {
				return errors.New("forced")
			}
			return nil
		})
		return er
	}
	if er := call(a, 28180, 1, false); !IsRefusal(er) {
		t.Fatal("no participation", er)
	}
	if er := call(a, 16180, 815, false); !IsRefusal(er) {
		t.Fatal("wrong activity", er)
	}
	if er := call(a, 16180, 816, true); er == nil || IsRefusal(er) {
		t.Fatal(er)
	}
	r, _ := a.LoadOrCreate(acc, makeRole)
	if Get(r, 16180) != 0 {
		t.Fatal("rollback leaked")
	}
	_, err = a.Transaction(acc, makeRole, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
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
			errs <- call(s, 28180, 1, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	if err = call(a, 28180, 0, false); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makeRole)
	if err != nil || Get(r, 16180) != 816 || Get(r, 28180) != 1 {
		t.Fatal("lost persistence", err)
	}
	_, end, show := e.activityPeriod()
	now = time.Unix(end+1, 0)
	if er := call(c, 28180, 1, false); !IsRefusal(er) {
		t.Fatal("late ack", er)
	}
	now = time.Unix(show+1, 0)
	_, err = c.Transaction(acc, makeRole, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(acc, makeRole)
	if Get(r, 28180) != 0 {
		t.Fatal("period leaked")
	}
	if err = call(c, 28180, 1, false); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(acc, makeRole)
	r.Set(Key(2004, 5150), false)
	if er := e.JoyLifeUISetting(r, 16180, 816); !IsRefusal(er) {
		t.Fatal("locked", er)
	}
	if er := e.JoyLifeUISetting(r, 17180, 1); !IsRefusal(er) {
		t.Fatal("forged reward", er)
	}
}
