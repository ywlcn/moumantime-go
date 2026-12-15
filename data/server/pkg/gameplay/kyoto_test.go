package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestKyotoAtomicShotsRewardsAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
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
	account := fmt.Sprintf("kyoto-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91845, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5151), true)
		r.Set(Key(13005, 101000), 500)
		return r
	}
	tx := func(st *storage.Store, fn func(*storage.Role) error) error {
		_, er := st.Transaction(account, maker, fn)
		return er
	}
	nonce := fmt.Sprintf("%016x%032x", now.Unix(), 845)
	seq := int64(1)
	run := func(r *storage.Role) error {
		_, er := e.LimitedReceipt(r, nonce, seq, "kyoto.shoot", nil, func(c *storage.Role) (any, error) { return e.Kyoto(c, "shoot", 1, 1, "") })
		return er
	}
	if er := tx(a, run); !IsRefusal(er) {
		t.Fatal("unselected shoot", er)
	}
	if er := tx(a, func(r *storage.Role) error {
		if !IsRefusal(e.KyotoUISetting(r, Key(2183, 845), 1)) {
			return errors.New("early batch enabled")
		}
		if _, er := e.Kyoto(r, "reset", 1, 0, ""); !IsRefusal(er) {
			return errors.New("early reset")
		}
		_, er := e.Kyoto(r, "chooseReward", 1, 0, "101=1#102=2#103=1")
		return er
	}); er != nil {
		t.Fatal(er)
	}
	abort := errors.New("abort")
	if er := tx(a, func(r *storage.Role) error {
		if er := run(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := tx(st, run); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, err := b.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.kyotoState(r)
	if err != nil || s.Shots != 1 || s.Kills != 0 || Get(r, Key(13005, 101000)) != 499 || Get(r, Key(13005, 100000)) != 100 {
		t.Fatal("repeat/rollback", s, err)
	}
	if er := tx(a, func(r *storage.Role) error { _, er := e.Kyoto(r, "chooseReward", 1, 0, "101=2#102=2#103=2"); return er }); !IsRefusal(er) {
		t.Fatal("changed committed choice")
	}
	for round := 0; round < 4; round++ {
		start := 0
		if round == 0 {
			start = 1
		}
		for hit := start; hit < 9; hit++ {
			seq++
			if er := tx(a, run); er != nil {
				t.Fatal(er)
			}
		}
		if er := tx(a, func(r *storage.Role) error {
			s, er := e.kyotoState(r)
			if er != nil {
				return er
			}
			if len(s.Area.FightMonster) != 0 || !s.Area.CanReset {
				return errors.New("missing real boss result")
			}
			if _, er = e.Kyoto(r, "reset", 1, 0, ""); er != nil {
				return er
			}
			_, er = e.Kyoto(r, "chooseReward", 1, 0, "101=1#102=2#103=1")
			return er
		}); er != nil {
			t.Fatal(er)
		}
	}
	if er := tx(a, func(r *storage.Role) error {
		if er := e.KyotoUISetting(r, Key(2183, 845), 1); er != nil {
			return er
		}
		_, er := e.Kyoto(r, "shoot", 1, 10, "")
		return er
	}); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	s, _ = e.kyotoState(r)
	if s.Shots != 45 || s.Kills != 15 || Get(r, Key(13005, 101000)) != 455 || Get(r, Key(13005, 100000)) != 4500 || Get(r, Key(13005, 112001)) != 50 || Get(r, Key(13005, 112002)) != 25 {
		t.Fatal("award/cost/reopen mismatch", s)
	}
	if er := tx(a, func(r *storage.Role) error {
		before := Get(r, Key(13005, 100000))
		for i := 0; i < 3; i++ {
			if _, er := e.Kyoto(r, "getReward", 1, 0, ""); er != nil {
				return er
			}
		}
		if before != Get(r, Key(13005, 100000)) {
			return errors.New("reward query duplicated grant")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	now = now.Add(6 * 24 * time.Hour)
	if er := tx(a, func(r *storage.Role) error { _, er := e.Kyoto(r, "reset", 1, 0, ""); return er }); !IsRefusal(er) {
		t.Fatal("settlement write allowed", er)
	}
	now = now.Add(24 * time.Hour)
	if er := tx(a, func(r *storage.Role) error {
		s, er := e.kyotoState(r)
		if er != nil {
			return er
		}
		if s.Shots != 0 || s.Kills != 0 || len(s.Area.ChooseReward) != 0 {
			return errors.New("week reset")
		}
		return e.KyotoProject(r)
	}); er != nil {
		t.Fatal(er)
	}
}
