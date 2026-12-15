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

func TestWonderlandScoreDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-score-%d", time.Now().UnixNano())
	world, actor := prefix+"-world", prefix+"-actor"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, actor: func() *storage.Role {
		r := teamPveTestRole(t, e, 32001, actor)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 170120), 10)
		r.Set(Key(13005, 101000), 0)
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
	explore := func(rs map[string]*storage.Role, p WonderlandPosition) error {
		_, _, _, err := e.WonderlandExplore(rs[world], rs[actor], 819, p)
		return err
	}
	if err := tx(a, func(rs map[string]*storage.Role) error { return explore(rs, WonderlandPosition{25, 14}) }); !IsRefusal(err) {
		t.Fatal("unentered", err)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandFoundation(rs[world], rs[actor], "enterActivity", 819)
		if err != nil {
			return err
		}
		_, err = e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 15})
		return err
	}))
	err := tx(a, func(rs map[string]*storage.Role) error {
		if er := explore(rs, WonderlandPosition{25, 14}); er != nil {
			return er
		}
		return errors.New("rollback")
	})
	if err == nil {
		t.Fatal("rollback")
	}
	check := func(rs map[string]*storage.Role, n int64) error {
		book, err := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if err != nil {
			return err
		}
		g := book.Groups[fmt.Sprintf("p:%d", rs[actor].ID)]
		out, er := e.WonderlandFoundation(rs[world], rs[actor], "getUserData", 819)
		if er != nil {
			return er
		}
		if wonderExplorationScores(g)[rs[actor].ID] != n || out.(map[string]any)["userData"].(map[string]any)["score"] != n {
			return errors.New("score projection")
		}
		if int64(len(g.Floor.Islands[0].Lattice)) != n || Get(rs[actor], Key(13005, 170120)) != 10-n || Get(rs[actor], Key(13005, 101000)) != n {
			return fmt.Errorf("count/energy/reward mismatch n=%d", n)
		}
		return nil
	}
	must(tx(a, func(rs map[string]*storage.Role) error { return check(rs, 0) }))
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			err := tx(s, func(rs map[string]*storage.Role) error { return explore(rs, WonderlandPosition{25, 14}) })
			if err == nil {
				successes.Add(1)
			} else if !IsRefusal(err) {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(err)
	}
	if successes.Load() != 1 {
		t.Fatal("concurrent successes", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 1) }))
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 14})
		return err
	}))
	for _, p := range []WonderlandPosition{{25, 14}, {25, 16}, {0, 0}, {-1, 0}} {
		if err := tx(c, func(rs map[string]*storage.Role) error { return explore(rs, p) }); !IsRefusal(err) {
			t.Fatal("invalid", p, err)
		}
	}
	must(tx(c, func(rs map[string]*storage.Role) error { return explore(rs, WonderlandPosition{24, 14}) }))
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 2) }))
	must(tx(c, func(rs map[string]*storage.Role) error { rs[actor].Set(Key(13005, 170120), 0); return nil }))
	if err := tx(c, func(rs map[string]*storage.Role) error { return explore(rs, WonderlandPosition{26, 14}) }); !IsRefusal(err) {
		t.Fatal("energy refusal", err)
	}
	now = period
	if err := tx(c, func(rs map[string]*storage.Role) error { return explore(rs, WonderlandPosition{26, 14}) }); !IsRefusal(err) {
		t.Fatal("stage", err)
	}
}
