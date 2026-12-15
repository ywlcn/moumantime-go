package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWonderlandFoundationDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, show := e.activityPeriod()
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
	prefix := fmt.Sprintf("wonder-foundation-%d", time.Now().UnixNano())
	world := prefix + "-world"
	accounts := []string{prefix + "-one", prefix + "-two", prefix + "-solo"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(31001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			return r
		}
	}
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
		u := &UnionRegistry{Guilds: map[int64]*UnionData{777: {ID: 777, Members: map[int64]UnionMember{rs[accounts[0]].ID: {ID: rs[accounts[0]].ID, Account: accounts[0]}, rs[accounts[1]].ID: {ID: rs[accounts[1]].ID, Account: accounts[1]}}}}}
		return writePrivate(rs[world], "unions", u)
	}))
	// A failed transaction does not enroll either the private user or shared group.
	err := tx(a, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandFoundation(rs[world], rs[accounts[0]], "enterActivity", 819)
		if err != nil {
			return err
		}
		return errors.New("forced rollback")
	})
	if err == nil {
		t.Fatal("rollback")
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		if rs[accounts[0]].Data[wonderUserKey] != nil || rs[world].Data[wonderWorldKey] != nil {
			return errors.New("rollback enrolled")
		}
		return nil
	}))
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
			errs <- tx(s, func(rs map[string]*storage.Role) error {
				_, er := e.WonderlandFoundation(rs[world], rs[accounts[i%3]], "getUserData", 819)
				return er
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(err)
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		book, err := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if err != nil {
			return err
		}
		if len(book.Groups) != 2 || len(book.Groups["u:777"].Members) != 2 {
			return errors.New("group isolation")
		}
		out, err := e.WonderlandFoundation(rs[world], rs[accounts[0]], "enterActivity", 819)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(out)
		if p := os.Getenv("WONDER_FOUNDATION_DATA"); p != "" {
			if err = os.WriteFile(p, raw, 0600); err != nil {
				return err
			}
		}
		u, _ := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if u.Position != (WonderlandPosition{25, 16}) || u.Island != 1 {
			return errors.New("actual spawn mismatch")
		}
		if _, err = e.WonderlandFoundation(rs[world], rs[accounts[0]], "leaveActivity", 0); err != nil {
			return err
		}
		if _, err = e.WonderlandFoundation(rs[world], rs[accounts[0]], "leaveActivity", 0); !IsRefusal(err) {
			return errors.New("duplicate leave")
		}
		return nil
	}))
	// Active session can leave after a membership change, but cannot borrow another group.
	must(tx(c, func(rs map[string]*storage.Role) error {
		u, err := ReadUnions(rs[world])
		if err != nil {
			return err
		}
		delete(u.Guilds[777].Members, rs[accounts[1]].ID)
		return writePrivate(rs[world], "unions", u)
	}))
	must(tx(a, func(rs map[string]*storage.Role) error {
		if _, err := e.WonderlandFoundation(rs[world], rs[accounts[1]], "getUserData", 819); !IsRefusal(err) {
			return errors.New("membership bypass")
		}
		_, err := e.WonderlandFoundation(rs[world], rs[accounts[1]], "leaveActivity", 0)
		return err
	}))
	now = period + 6*86400
	must(tx(a, func(rs map[string]*storage.Role) error {
		beforeWorld, _ := json.Marshal(rs[world])
		beforeRole, _ := json.Marshal(rs[accounts[2]])
		if _, err := e.WonderlandFoundation(rs[world], rs[accounts[2]], "getUserData", 819); err != nil {
			return err
		}
		afterWorld, _ := json.Marshal(rs[world])
		afterRole, _ := json.Marshal(rs[accounts[2]])
		if string(beforeWorld) != string(afterWorld) || string(beforeRole) != string(afterRole) {
			return errors.New("display read mutated state")
		}
		if _, err := e.WonderlandFoundation(rs[world], rs[accounts[2]], "enterActivity", 819); !IsRefusal(err) {
			return errors.New("display enrollment")
		}
		_, err := e.WonderlandFoundation(rs[world], rs[accounts[2]], "leaveActivity", 0)
		return err
	}))
	now = show
	must(tx(a, func(rs map[string]*storage.Role) error {
		if _, err := e.WonderlandFoundation(rs[world], rs[accounts[2]], "getUserData", 819); !IsRefusal(err) {
			return errors.New("expired user data")
		}
		return nil
	}))
	now = period + 8*86400
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandFoundation(rs[world], rs[accounts[1]], "getUserData", 819)
		if err != nil {
			return err
		}
		u, _ := readPrivate[*WonderlandUser](rs[accounts[1]], wonderUserKey)
		if u.Union != 0 || u.Period != period+7*86400 {
			return errors.New("new period")
		}
		return nil
	}))
	now = period
	must(tx(a, func(rs map[string]*storage.Role) error {
		if _, err := e.WonderlandFoundation(rs[world], rs[accounts[0]], "getUserData", 819); !IsRefusal(err) {
			return errors.New("prepare entry")
		}
		return nil
	}))
}
