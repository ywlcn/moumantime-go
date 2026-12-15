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

func TestWonderlandRankRewardDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-rank-reward-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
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
		for _, account := range accounts {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account}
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

	claim := func(rs map[string]*storage.Role, kind int64) error {
		_, er := e.WonderlandRankReward(rs[world], rs[accounts[0]], rs, kind, true)
		return er
	}
	if er := tx(a, func(rs map[string]*storage.Role) error { return claim(rs, 1610) }); !IsRefusal(er) {
		t.Fatal("early claim", er)
	}
	var baseline int64
	must(tx(a, func(rs map[string]*storage.Role) error {
		baseline = Get(rs[accounts[0]], Key(13005, 101000))
		return nil
	}))
	_, end, _ := e.activityPeriod()
	now = end
	for _, kind := range []int64{1610, 1611} {
		er := tx(a, func(rs map[string]*storage.Role) error {
			if er := claim(rs, kind); er != nil {
				return er
			}
			return errors.New("rollback")
		})
		if er == nil {
			t.Fatal("rollback")
		}
		must(tx(a, func(rs map[string]*storage.Role) error {
			state, er := e.WonderlandRankReward(rs[world], rs[accounts[0]], rs, kind, false)
			if er != nil {
				return er
			}
			if state.(map[string]any)["reward"] != false {
				return errors.New("receipt escaped rollback")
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
				er := tx(store, func(rs map[string]*storage.Role) error { return claim(rs, kind) })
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
			t.Fatal("concurrent claim", kind, successes.Load())
		}
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		if Get(rs[accounts[0]], Key(13005, 101000)) != baseline+8 {
			return errors.New("rank awards duplicated or lost")
		}
		for _, kind := range []int64{1610, 1611} {
			v, er := e.WonderlandRankReward(rs[world], rs[accounts[0]], rs, kind, false)
			if er != nil {
				return er
			}
			if v.(map[string]any)["reward"] != true {
				return errors.New("receipt lost")
			}
		}
		return nil
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandRankReward(rs[world], rs[accounts[1]], rs, 1610, true)
		return er
	}); !IsRefusal(er) {
		t.Fatal("zero score personal award", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		before := Get(rs[accounts[1]], Key(13005, 101000))
		_, er := e.WonderlandRankReward(rs[world], rs[accounts[1]], rs, 1611, true)
		if er != nil {
			return er
		}
		if Get(rs[accounts[1]], Key(13005, 101000)) != before+4 {
			return errors.New("real frozen member award")
		}
		return nil
	}))
	for _, kind := range []int64{1610, 1611} {
		if er := tx(c, func(rs map[string]*storage.Role) error { return claim(rs, kind) }); !IsRefusal(er) {
			t.Fatal("duplicate", kind, er)
		}
	}
}
