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

func TestChaosJourneyCityBuildDurable(t *testing.T) {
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
	p := fmt.Sprintf("chaos-build-%d", time.Now().UnixNano())
	world, account := p+"-world", p+"-actor"
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 100001), 1000)
		r.Set(Key(13005, 101000), 1)
		return r
	}}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(initial, f)
		return er
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7, Members: map[int64]UnionMember{rs[account].ID: {ID: rs[account].ID, Account: account}}}}})
	}); er != nil {
		t.Fatal(er)
	}
	build := func(s *storage.Store, kind, count, add int64, abort bool) error {
		return tx(s, func(rs map[string]*storage.Role) error {
			_, er := e.ChaosJourneyCityBuild(rs[world], rs[account], 818, kind, count, add)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
	}
	if er := build(a, 1, 1, 0, true); er == nil {
		t.Fatal("rollback missing")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			er := build(s, 1, 1, 0, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("double spend", wins.Load())
	}
	if er := build(a, 2, 1, 999, false); !IsRefusal(er) {
		t.Fatal("spoof exp accepted")
	}
	if er := build(a, 2, 1, 0, false); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	if er := tx(c, func(rs map[string]*storage.Role) error {
		r := rs[account]
		book, er := readPrivate[*ChaosJourneyCityBook](rs[world], chaosJourneyCityKey)
		if er != nil {
			return er
		}
		if book.Guilds[7].Level != 1 || book.Guilds[7].Exp != 6 || Get(r, Key(13005, 100001)) != 0 || Get(r, Key(13005, 101000)) != 0 {
			t.Fatal("reopen state")
		}
		r.Set(Key(13005, 100001), 4000)
		_, er = e.ChaosJourneyCityBuild(rs[world], r, 818, 1, 4, 0)
		if er != nil {
			return er
		}
		book, er = readPrivate[*ChaosJourneyCityBook](rs[world], chaosJourneyCityKey)
		if er != nil {
			return er
		}
		if book.Guilds[7].Level != 2 || book.Guilds[7].Exp != 0 {
			t.Fatal("level advancement")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		r := rs[account]
		book, er := readPrivate[*ChaosJourneyCityBook](rs[world], chaosJourneyCityKey)
		if er != nil {
			return er
		}
		book.Guilds[7].Level = 10
		book.Guilds[7].Exp = 0
		if er = writePrivate(rs[world], chaosJourneyCityKey, book); er != nil {
			return er
		}
		r.Set(Key(13005, 101000), 1)
		_, er = e.ChaosJourneyCityBuild(rs[world], r, 818, 2, 1, 0)
		if !IsRefusal(er) || Get(r, Key(13005, 101000)) != 1 {
			t.Fatal("cap spent")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
