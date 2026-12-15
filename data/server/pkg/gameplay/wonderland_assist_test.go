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

func TestWonderlandAssistDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-assist-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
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
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Members: map[int64]UnionMember{}}}}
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

	spawn := func(rs map[string]*storage.Role) error {
		actor := rs[accounts[0]]
		_, er := e.WonderlandMove(rs[world], actor, 819, 1, WonderlandPosition{25, 15})
		if er != nil {
			return er
		}
		_, _, _, er = e.WonderlandExplore(rs[world], actor, 819, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		_, er = e.WonderlandMove(rs[world], actor, 819, 1, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		for _, p := range []WonderlandPosition{{24, 14}, {26, 14}} {
			_, _, _, er = e.WonderlandExplore(rs[world], actor, 819, p)
			if er != nil {
				return er
			}
		}
		_, _, er = e.WonderlandGuardian(rs[world], actor, "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14})
		return er
	}
	must(tx(a, spawn))
	hit := func(rs map[string]*storage.Role, who int, invite bool) error {
		ids := []int64{}
		if invite {
			ids = append(ids, rs[accounts[1]].ID)
		}
		_, _, er := e.WonderlandGuardian(rs[world], rs[accounts[who]], "battleFieldOperate", 819, 1, 0, 6, WonderlandPosition{}, WonderlandSupport{Roles: rs, IDs: ids})
		return er
	}
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := hit(rs, 0, true); er != nil {
			return er
		}
		return errors.New("forced rollback")
	})
	if er == nil {
		t.Fatal("rollback")
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		q, er := e.WonderlandAssistCounts(rs[accounts[1]])
		if er != nil {
			return er
		}
		book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if er != nil {
			return er
		}
		if q.Invited != 0 || book.Groups["u:778"].Guardians[1].Damage != 0 {
			return errors.New("rollback assistance")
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
			s := a
			if i%2 == 1 {
				s = b
			}
			er := tx(s, func(rs map[string]*storage.Role) error { return hit(rs, 0, true) })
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
		q, er := e.WonderlandAssistCounts(rs[accounts[1]])
		if er != nil {
			return er
		}
		book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if er != nil {
			return er
		}
		guard := book.Groups["u:778"].Guardians[1]
		if q.Invited != 1 || q.Helped != 0 || len(guard.Contributions) != 2 || guard.Damage >= guard.HP {
			return errors.New("actual helper contributions")
		}
		return nil
	}))
	now++
	must(tx(c, func(rs map[string]*storage.Role) error { return hit(rs, 0, false) }))
	now++
	if er := tx(c, func(rs map[string]*storage.Role) error { return hit(rs, 0, true) }); !IsRefusal(er) {
		t.Fatal("repeat kill", er)
	}
	// Next genuine test week supplies a fresh guardian; quotas reset by actual day semantics.
	now += 604800
	must(tx(c, func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		if er := spawn(rs); er != nil {
			return er
		}
		peer := rs[accounts[1]]
		if _, er := e.WonderlandMove(rs[world], peer, 819, 1, WonderlandPosition{25, 14}); er != nil {
			return er
		}
		_, _, er := e.WonderlandGuardian(rs[world], peer, "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14})
		return er
	}))
	must(tx(c, func(rs map[string]*storage.Role) error { return hit(rs, 1, false) }))
	now++
	if er := tx(c, func(rs map[string]*storage.Role) error { return hit(rs, 1, false) }); !IsRefusal(er) {
		t.Fatal("assistance quota", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		q, er := e.WonderlandAssistCounts(rs[accounts[1]])
		if er != nil {
			return er
		}
		if q.Helped != 1 || q.Invited != 0 {
			return errors.New("separate quotas")
		}
		return nil
	}))
}
