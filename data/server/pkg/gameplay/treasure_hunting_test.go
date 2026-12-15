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

func TestTreasureHuntingConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("hunting-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91810, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5052), true)
		r.Set(Key(13005, 142102), 100)
		return r
	}
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	race := func(fn func(*storage.Role) error) {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if er := tx(s, fn); er != nil {
					t.Error(er)
				}
			}()
		}
		wg.Wait()
	}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	run := func(seq int64, op string) func(*storage.Role) error {
		return func(r *storage.Role) error {
			_, er := e.LimitedReceipt(r, nonce, seq, "treasurehunting."+op, nil, func(c *storage.Role) (any, error) { return e.TreasureHunting(c, op, nil) })
			return er
		}
	}
	if er := tx(a, run(1, "pass")); !IsRefusal(er) {
		t.Fatal("early pass", er)
	}
	if er := tx(a, func(r *storage.Role) error {
		if _, er := e.TreasureHunting(r, "custom", map[string]int64{"stage": 1, "index": 1}); er != nil {
			return er
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	abort := errors.New("abort")
	if er := tx(a, func(r *storage.Role) error {
		if er := run(2, "fire")(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	race(run(2, "fire"))
	r, _ := a.LoadOrCreate(account, maker)
	s, _ := e.huntingState(r)
	if s.Fires != 1 || len(s.Indexed) != 1 || Get(r, Key(13005, 142102)) != 99 || Get(r, Key(13005, 142101)) != 1 {
		t.Fatal("fire replay")
	}
	for seq := int64(3); seq <= 34; seq++ {
		r, _ = a.LoadOrCreate(account, maker)
		s, _ = e.huntingState(r)
		if huntingReady(s) {
			break
		}
		if er := tx(a, run(seq, "fire")); er != nil {
			t.Fatal(er)
		}
	}
	r, _ = a.LoadOrCreate(account, maker)
	before, _ := e.huntingState(r)
	v, er := e.Value(r, []any{int64(221), []any{}})
	if er != nil || v != 1 {
		t.Fatal("actual four symbols condition", v, er)
	}
	race(run(100, "pass"))
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	s, _ = e.huntingState(r)
	if s.Stage != 2 || len(s.Indexed) != 0 || len(s.Eyes) != 0 || s.Fires != before.Fires || Get(r, Key(13005, 142102)) != 100-s.Fires || Get(r, Key(13005, 100000)) != 3200 || Get(r, Key(13005, 112002)) != 5 {
		t.Fatal("pass accounting", s)
	}
	v, er = e.Value(r, []any{int64(221), []any{}})
	if er != nil || v != 0 {
		t.Fatal("stale condition", v, er)
	}
	if er := tx(a, func(r *storage.Role) error {
		r.Set(Key(13005, 142102), 0)
		_, er := e.TreasureHunting(r, "custom", map[string]int64{"stage": 2, "index": 0})
		if er != nil {
			return er
		}
		_, er = e.TreasureHunting(r, "fire", nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("insufficient cost", er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	s, _ = e.huntingState(r)
	if s.Custom[2] != -1 || Get(r, Key(13005, 142102)) == 0 {
		t.Fatal("rollback")
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(a, e.TreasureHuntingProject); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	s, _ = e.huntingState(r)
	if s.Stage != 1 || s.Fires != 0 || len(s.Indexed) != 0 {
		t.Fatal("period reset")
	}
}
