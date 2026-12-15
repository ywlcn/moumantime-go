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

func TestLycheePosterConcurrentRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("lychee-poster-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return &storage.Role{Account: account, ID: 2201, Attributes: map[string]any{}} }

	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(Key(2004, 6140), true)
		r.Set(1061, 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(s *storage.Store, v int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			if er := e.LycheePosterAck(r, Key(9063, 6140), v); er != nil {
				return er
			}
			if abort {
				return errors.New("rollback guide")
			}
			return nil
		})
		return er
	}
	today := (e.Sec()+28800)/86400 + 1
	if apply(a, today, true) == nil {
		t.Fatal("rollback not triggered")
	}
	r, _ := b.LoadOrCreate(account, maker)
	if Get(r, Key(9063, 6140)) != 0 {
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
			if er := apply(s, today, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if er := apply(a, today-1, false); er != nil {
		t.Fatal(er)
	}
	if er := apply(a, today+1, false); !IsRefusal(er) {
		t.Fatal("invalid ack accepted")
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(9063, 6140)) != today {
		t.Fatal("reopen lost intro")
	}
	for _, id := range []int64{9063, 613909063, 614109063} {
		if !IsRefusal(e.LycheePosterAck(r, id, today)) {
			t.Fatal("wrong key accepted")
		}
	}
	if er := apply(c, today-2, false); !IsRefusal(er) {
		t.Fatal("old arbitrary day accepted")
	}
	now = now.Add(24 * time.Hour)
	if er := apply(c, today, false); er != nil {
		t.Fatal("midnight-delayed acknowledgement", er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(9063, 6140)) != today {
		t.Fatal("delayed day suppressed new day")
	}
	if er := apply(c, today+1, false); er != nil {
		t.Fatal("new day ack", er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(9063, 6140)) != today+1 {
		t.Fatal("new day not saved")
	}
	r.Set(Key(2004, 6140), false)
	if !IsRefusal(e.LycheePosterAck(r, Key(9063, 6140), today)) {
		t.Fatal("locked accepted")
	}
}
