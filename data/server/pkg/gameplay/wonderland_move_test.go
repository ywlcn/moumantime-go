package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWonderlandMoveDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	prefix := fmt.Sprintf("wonder-move-%d", time.Now().UnixNano())
	world, actor := prefix+"-world", prefix+"-actor"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, actor: func() *storage.Role {
		r := teamPveTestRole(t, e, 32001, actor)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(Key(1024, 1), 102001)
		return r
	}}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(makers, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 16})
		if !IsRefusal(err) {
			return errors.New("unentered move allowed")
		}
		_, err = e.WonderlandFoundation(rs[world], rs[actor], "enterActivity", 819)
		return err
	}))
	move := func(rs map[string]*storage.Role, island int64, p WonderlandPosition) error {
		_, err := e.WonderlandMove(rs[world], rs[actor], 819, island, p)
		return err
	}
	err := tx(a, func(rs map[string]*storage.Role) error {
		if err := move(rs, 2, WonderlandPosition{8, 21}); err != nil {
			return err
		}
		return errors.New("forced rollback")
	})
	if err == nil {
		t.Fatal("rollback")
	}
	check := func(rs map[string]*storage.Role, island int64, p WonderlandPosition) error {
		u, err := readPrivate[*WonderlandUser](rs[actor], wonderUserKey)
		if err != nil {
			return err
		}
		if u.Island != island || u.Position != p {
			return fmt.Errorf("position %+v", u)
		}
		return nil
	}
	must(tx(a, func(rs map[string]*storage.Role) error { return check(rs, 1, WonderlandPosition{25, 16}) }))
	for _, bad := range []struct {
		i int64
		p WonderlandPosition
	}{{1, WonderlandPosition{-1, 16}}, {1, WonderlandPosition{0, 0}}, {99, WonderlandPosition{25, 16}}, {2, WonderlandPosition{25, 16}}} {
		err := tx(a, func(rs map[string]*storage.Role) error { return move(rs, bad.i, bad.p) })
		if !IsRefusal(err) {
			t.Fatalf("bad %+v %v", bad, err)
		}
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
			errs <- tx(s, func(rs map[string]*storage.Role) error { return move(rs, 2, WonderlandPosition{8, 21}) })
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(err)
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 2, WonderlandPosition{8, 21}) }))
	must(tx(c, func(rs map[string]*storage.Role) error { return move(rs, 1, WonderlandPosition{25, 16}) }))
	// The other authored entrance is connected by a cardinal path.
	must(tx(c, func(rs map[string]*storage.Role) error { return move(rs, 1, WonderlandPosition{24, 16}) }))
	now = period
	err = tx(c, func(rs map[string]*storage.Role) error { return move(rs, 2, WonderlandPosition{8, 21}) })
	if !IsRefusal(err) {
		t.Fatal("prepare move", err)
	}
	now = period + 7*86400 + 2*86400
	err = tx(c, func(rs map[string]*storage.Role) error { return move(rs, 2, WonderlandPosition{8, 21}) })
	if !IsRefusal(err) {
		t.Fatal("stale move", err)
	}
}
