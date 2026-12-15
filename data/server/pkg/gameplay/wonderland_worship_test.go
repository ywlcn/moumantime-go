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

func TestWonderlandWorshipDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	prefix := fmt.Sprintf("wonder-worship-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-c"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(7001, "leader-before")
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170120), 100)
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
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Leader: 35001, Flag: 1, Members: map[int64]UnionMember{}}}}
		u.Guilds[779] = &UnionData{ID: 779, Leader: 35003, Members: map[int64]UnionMember{35003: {ID: 35003, Account: accounts[2], Job: 1}}}
		for _, account := range accounts[:2] {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account, Job: 1}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		return nil
	}))

	must(tx(a, func(rs map[string]*storage.Role) error {
		return wonderClearFloorTest(e, rs[world], rs[accounts[0]], func() { now++ })
	}))

	claim := func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandWorship(rs[world], rs[accounts[0]], rs)
		return err
	}
	if er := tx(a, claim); !IsRefusal(er) {
		t.Fatal("early", er)
	}
	_, end, _ := e.activityPeriod()
	now = end
	var before int64
	must(tx(a, func(rs map[string]*storage.Role) error { before = Get(rs[accounts[0]], Key(13005, 101000)); return nil }))
	abort := errors.New("forced rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := claim(rs); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if r.Data[wonderWorshipKey] != nil || Get(r, 5314) != 0 || Get(r, Key(13005, 101000)) != before {
			return errors.New("rollback escaped")
		}
		return nil
	}))
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			er := tx(store, claim)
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
		t.Fatal("claims", successes.Load())
	}
	c := open()
	defer c.Close()
	if er := tx(c, claim); !IsRefusal(er) {
		t.Fatal("reopen duplicate", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		x, er := readPrivate[*wonderWorshipReceipt](r, wonderWorshipKey)
		if er != nil {
			return er
		}
		if x == nil || x.Champion != 778 || x.Amount != 1 || Get(r, Key(13005, 101000)) != before+1 {
			return errors.New("durability")
		}
		if er = e.WonderlandWorshipAck(r, 819); er != nil {
			return er
		}
		if !IsRefusal(e.WonderlandWorshipAck(r, 0)) {
			return errors.New("forged reset")
		}
		_, er = e.WonderlandWorship(rs[world], rs[accounts[1]], rs)
		return er
	}))
	for _, mode := range []string{"foreign", "unregistered", "no-champion"} {
		if er := tx(c, func(rs map[string]*storage.Role) error {
			r := rs[accounts[2]]
			switch mode {
			case "foreign":
				r.Set(1061, 2)
			case "unregistered":
				delete(r.Data, wonderUserKey)
			case "no-champion":
				f, er := readPrivate[*WonderlandRanks](rs[world], "wonderland:rank:1")
				if er != nil {
					return er
				}
				f.Union = nil
				if er = writePrivate(rs[world], "wonderland:rank:1", f); er != nil {
					return er
				}
			}
			_, er := e.WonderlandWorship(rs[world], r, rs)
			return er
		}); !IsRefusal(er) {
			t.Fatal(mode, er)
		}
	}
	_, _, show := e.activityPeriod()
	now = show
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandWorship(rs[world], rs[accounts[2]], rs)
		return er
	}); !IsRefusal(er) {
		t.Fatal("expired", er)
	}
	now = p + 7*86400
	must(tx(c, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if er := e.WonderlandWorshipProject(r); er != nil {
			return er
		}
		if Get(r, 5314) != 0 {
			return errors.New("new period stale like")
		}
		return nil
	}))
}
