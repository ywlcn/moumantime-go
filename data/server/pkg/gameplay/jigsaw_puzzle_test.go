package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJigsawPuzzleRewardsConcurrentAndRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, err = storage.OpenConfig(config)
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
	account := fmt.Sprintf("jigsaw-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91123, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8032), true)
		return r
	}
	mutate := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	if err := mutate(a, e.JigsawPuzzleProject); err != nil {
		t.Fatal(err)
	}
	race := func(fn func(*storage.Role) error) {
		var win atomic.Int64
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := a
				if i%2 == 1 {
					st = b
				}
				er := mutate(st, fn)
				if er == nil {
					win.Add(1)
				} else if !IsRefusal(er) {
					t.Error(er)
				}
			}(i)
		}
		wg.Wait()
		if win.Load() != 1 {
			t.Fatalf("successes=%d", win.Load())
		}
	}
	race(func(r *storage.Role) error {
		_, err := e.GenericActivityClaim(r, JigsawPuzzleActivityID, []int64{101}, false)
		return err
	})
	race(func(r *storage.Role) error {
		_, err := e.JigsawPuzzleActivate(r, JigsawPuzzleActivityID, 1)
		return err
	})
	for _, index := range []int64{0, 26, -1} {
		if er := mutate(a, func(r *storage.Role) error {
			_, err := e.JigsawPuzzleActivate(r, JigsawPuzzleActivityID, index)
			return err
		}); !IsRefusal(er) {
			t.Fatalf("invalid tile accepted %d %v", index, er)
		}
	}
	rollback := errors.New("rollback fixture")
	if er := mutate(a, func(r *storage.Role) error {
		if _, err := e.JigsawPuzzleActivate(r, JigsawPuzzleActivityID, 2); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(er, rollback) {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 105004)) != 4 || Get(r, Key(2332, 1)) != 1 || Get(r, Key(2332, 2)) != 0 {
		t.Fatal("rollback/reopen state wrong")
	}
	if er := mutate(a, func(r *storage.Role) error {
		for i := int64(2); i <= 5; i++ {
			if _, err := e.JigsawPuzzleActivate(r, JigsawPuzzleActivityID, i); err != nil {
				return err
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	race(func(r *storage.Role) error {
		_, err := e.GenericActivityClaim(r, JigsawPuzzleActivityID, []int64{1}, false)
		return err
	})
	r, err = a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110065)) != 2 {
		t.Fatal("milestone not granted once")
	}
	if er := mutate(a, func(r *storage.Role) error {
		_, err := e.GenericActivityClaim(r, JigsawPuzzleActivityID, []int64{102}, false)
		return err
	}); !IsRefusal(er) {
		t.Fatal("future day unlocked", er)
	}
	now = now.Add(24 * time.Hour)
	if er := mutate(a, e.JigsawPuzzleProject); er != nil {
		t.Fatal(er)
	}
	if er := mutate(a, func(r *storage.Role) error {
		_, err := e.GenericActivityClaim(r, JigsawPuzzleActivityID, []int64{102}, false)
		return err
	}); er != nil {
		t.Fatal(er)
	}
	now = now.Add(6 * 24 * time.Hour)
	if er := mutate(a, e.JigsawPuzzleProject); er != nil {
		t.Fatal(er)
	}
	r, err = a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2332, 1)) != 0 || Get(r, 1332) != JigsawPuzzleActivityID {
		t.Fatal("new week projection stale")
	}
}
