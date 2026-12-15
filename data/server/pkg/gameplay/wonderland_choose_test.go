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

func TestWonderlandChooseDurable(t *testing.T) {
	t.Run("correct", func(t *testing.T) { wonderChooseDurable(t, 0, 1) })
	t.Run("incorrect", func(t *testing.T) { wonderChooseDurable(t, 1, 0) })
}
func wonderChooseDurable(t *testing.T, index, reward int64) {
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
	prefix := fmt.Sprintf("wonder-choose-%d", time.Now().UnixNano())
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

	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandFoundation(rs[world], rs[actor], "enterActivity", 819)
		if er != nil {
			return er
		}
		_, er = e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 15})
		if er != nil {
			return er
		}
		_, _, _, er = e.WonderlandExplore(rs[world], rs[actor], 819, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		_, er = e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		for _, p := range []WonderlandPosition{{24, 14}, {26, 14}} {
			_, _, _, er = e.WonderlandExplore(rs[world], rs[actor], 819, p)
			if er != nil {
				return er
			}
		}
		_, _, er = e.WonderlandGuardian(rs[world], rs[actor], "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14})
		return er
	}))
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{24, 14})
		if er != nil {
			return er
		}
		_, _, _, er = e.WonderlandExplore(rs[world], rs[actor], 819, WonderlandPosition{24, 13})
		return er
	}))
	hit := func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandChoose(rs[world], rs[actor], 819, 1, index, WonderlandPosition{24, 13})
		return er
	}
	check := func(rs map[string]*storage.Role, hits int64) error {
		book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if er != nil {
			return er
		}
		floor := book.Groups[fmt.Sprintf("p:%d", rs[actor].ID)].Floor
		if Get(rs[actor], Key(13005, 101000)) != 2+hits*reward || Get(rs[actor], Key(13005, 170120)) != 6 {
			return errors.New("choice economy")
		}
		for _, c := range floor.Islands[0].Lattice {
			if c.Position == (WonderlandPosition{24, 13}) {
				if c.Finish != hits {
					return errors.New("choice receipt")
				}
				return nil
			}
		}
		return errors.New("missing choice")
	}
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := hit(rs); er != nil {
			return er
		}
		return errors.New("forced rollback")
	})
	if er == nil {
		t.Fatal("rollback")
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
			er := tx(s, hit)
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	if successes.Load() != 1 {
		t.Fatal("simultaneous hit", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 1) }))
	if er := tx(c, hit); !IsRefusal(er) {
		t.Fatal("replay", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 1) }))
}
