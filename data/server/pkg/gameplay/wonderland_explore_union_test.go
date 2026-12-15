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

func TestWonderlandExploreSharedUnion(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(p+2*86400, 0) }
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
	prefix := fmt.Sprintf("wonder-explore-union-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(34001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170120), 10)
			r.Set(Key(13005, 101000), 0)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	must := func(er error) {
		t.Helper()
		if er != nil {
			t.Fatal(er)
		}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{777: {ID: 777, Members: map[int64]UnionMember{}}}}
		for _, account := range accounts {
			r := rs[account]
			u.Guilds[777].Members[r.ID] = UnionMember{ID: r.ID, Account: account}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
			if _, er := e.WonderlandMove(rs[world], rs[account], 819, 1, WonderlandPosition{25, 15}); er != nil {
				return er
			}
		}
		return nil
	}))
	var successes atomic.Int32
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
			er := tx(s, func(rs map[string]*storage.Role) error {
				_, rec, _, er := e.WonderlandExplore(rs[world], rs[accounts[i%2]], 819, WonderlandPosition{25, 14})
				if er == nil && len(rec) != 2 {
					return errors.New("missing real peers")
				}
				return er
			})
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
		t.Fatal(successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		energy, jade := int64(0), int64(0)
		for _, account := range accounts {
			energy += Get(rs[account], Key(13005, 170120))
			jade += Get(rs[account], Key(13005, 101000))
		}
		book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if er != nil {
			return er
		}
		if energy != 19 || jade != 1 || len(book.Groups["u:777"].Floor.Islands[0].Lattice) != 1 {
			return fmt.Errorf("shared result %d/%d", energy, jade)
		}
		return nil
	}))
	// A historical participant who left the actual union must not receive updates.
	must(tx(c, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[777].Members, rs[accounts[1]].ID)
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		if _, er = e.WonderlandMove(rs[world], rs[accounts[0]], 819, 1, WonderlandPosition{25, 14}); er != nil {
			return er
		}
		_, rec, _, er := e.WonderlandExplore(rs[world], rs[accounts[0]], 819, WonderlandPosition{24, 14})
		if er != nil {
			return er
		}
		if len(rec) != 1 || rec[accounts[0]] == 0 {
			return errors.New("former union recipient")
		}
		return nil
	}))
}
