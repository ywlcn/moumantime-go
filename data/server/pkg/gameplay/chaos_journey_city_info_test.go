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

func TestChaosJourneyCityInfoDurable(t *testing.T) {
	e := teamPveTestEngine(t)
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
	prefix := fmt.Sprintf("chaos-city-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	makeActor := func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		return r
	}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: makeActor}
	_, er := a.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i := int64(1); i <= 7; i++ {
			u.Guilds[i] = &UnionData{ID: i, Members: map[int64]UnionMember{i: {ID: i, Account: fmt.Sprint(i)}}}
		}
		u.Guilds[7].Members = map[int64]UnionMember{rs[account].ID: {ID: rs[account].ID, Account: account}}
		return writePrivate(rs[world], "unions", u)
	})
	if er != nil {
		t.Fatal(er)
	}
	tx := func(s *storage.Store, abort bool) (any, error) {
		var out any
		_, er := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.ChaosJourneyCityInfo(rs[world], rs[account], 818, 0)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return out, er
	}
	if _, er = tx(a, true); er == nil {
		t.Fatal("rollback missing")
	}
	_, er = a.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		book, err := readPrivate[*ChaosJourneyCityBook](rs[world], chaosJourneyCityKey)
		if book != nil {
			t.Fatal("rollback leaked roster")
		}
		return err
	})
	if er != nil {
		t.Fatal(er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			v, err := tx(s, false)
			if err != nil {
				t.Error(err)
				return
			}
			m := v.(map[string]any)
			if m["tier"] != int64(1) || m["groupId"] != int64(2) || m["myUnionId"] != int64(7) || m["cityWarEnabled"] != false {
				t.Error(m)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	if _, er = tx(c, false); er != nil {
		t.Fatal(er)
	}
	_, er = c.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		u, err := ReadUnions(rs[world])
		if err != nil {
			return err
		}
		delete(u.Guilds[7].Members, rs[account].ID)
		u.Guilds[1].Members[rs[account].ID] = UnionMember{ID: rs[account].ID, Account: account}
		if err = writePrivate(rs[world], "unions", u); err != nil {
			return err
		}
		v, err := e.ChaosJourneyCityInfo(rs[world], rs[account], 818, 0)
		if err != nil {
			return err
		}
		m := v.(map[string]any)
		if m["tier"] != int64(0) || m["myUnionId"] != int64(1) {
			t.Fatal("guild switch borrowed qualification", m)
		}
		if _, err = e.ChaosJourneyCityInfo(rs[world], rs[account], 818, 1); !IsRefusal(err) {
			t.Fatal("unsupported energy accepted")
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
}
