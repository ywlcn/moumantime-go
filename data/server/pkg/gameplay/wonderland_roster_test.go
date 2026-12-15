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

func TestWonderlandRosterDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-roster-%d", time.Now().UnixNano())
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

	query := func(rs map[string]*storage.Role, union int64, ids []int64) ([]map[string]any, error) {
		out, er := e.WonderlandRoster(rs[world], rs[accounts[0]], rs, 819, union, ids)
		if er != nil {
			return nil, er
		}
		return out.(map[string]any)["userData"].([]map[string]any), nil
	}
	check := func(rs map[string]*storage.Role) error {
		rows, er := query(rs, 0, nil)
		if er != nil {
			return er
		}
		if len(rows) != 2 {
			return errors.New("real roster count")
		}
		for _, r := range rows {
			if r["power"].(int64) <= 0 || r["canPveInviteNum"].(int64) != 3 {
				return errors.New("power or invented quota")
			}
		}
		return nil
	}
	must(tx(a, check))
	if er := tx(a, func(rs map[string]*storage.Role) error { _, er := query(rs, 779, nil); return er }); !IsRefusal(er) {
		t.Fatal("foreign guild", er)
	}
	before := map[string]string{}
	must(tx(a, func(rs map[string]*storage.Role) error {
		for account, r := range rs {
			raw, _ := json.Marshal(r)
			before[account] = string(raw)
		}
		return nil
	}))
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := check(rs); er != nil {
			return er
		}
		return errors.New("forced read rollback")
	})
	if er == nil {
		t.Fatal("rollback")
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
			errs <- tx(s, check)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		if er := check(rs); er != nil {
			return er
		}
		for account, r := range rs {
			raw, _ := json.Marshal(r)
			if string(raw) != before[account] {
				return errors.New("query changed role")
			}
		}
		rows, er := query(rs, 778, []int64{rs[accounts[1]].ID})
		if er != nil {
			return er
		}
		if len(rows) != 1 || rows[0]["userId"].(int64) != rs[accounts[1]].ID {
			return errors.New("subset")
		}
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[778].Members, rs[accounts[1]].ID)
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		rows, er = query(rs, 0, nil)
		if er != nil {
			return er
		}
		if len(rows) != 1 {
			return errors.New("former member leaked")
		}
		return nil
	}))
}
