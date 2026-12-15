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

func TestJoyLifeCivilRecoveryDurable(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("joy-civil-recovery-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}

	recover := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			er := e.JoyLifeCivilizationRecoverItem(r)
			if er == nil && abort {
				return errors.New("forced rollback")
			}
			return er
		})
		return er
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.JoyLifeCivilizationEnergyUse(r, 816, 3); return er })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(899 * time.Second)
	if err = recover(a, false); err != nil {
		t.Fatal(err)
	}
	check := func(s *storage.Store, want int64) {
		r, er := s.LoadOrCreate(account, maker)
		if er != nil || Get(r, Key(13005, 173112)) != want {
			t.Fatal("energy", want, er)
		}
		v, er := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(816))
		if er != nil || v.Luck != 3 || v.Used != 3 || Get(r, Key(13005, 155011)) != 0 {
			t.Fatal("unrelated state", v, er)
		}
	}
	check(a, 27)
	now = now.Add(time.Second)
	if er := recover(a, true); er == nil || IsRefusal(er) {
		t.Fatal("rollback", er)
	}
	check(a, 27)
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			results <- recover(s, false)
		}(i)
	}
	wg.Wait()
	close(results)
	for er := range results {
		if er != nil {
			t.Fatal(er)
		}
	}
	c := open()
	defer c.Close()
	check(c, 28)
	now = now.Add(10 * 900 * time.Second)
	if err = recover(a, false); err != nil {
		t.Fatal(err)
	}
	check(c, 30)
	// Recovery belongs to inventory; another currently selected activity does not redirect it.
	_, err = a.Transaction(account, maker, func(r *storage.Role) error { r.Set(16180, 814); return e.JoyLifeCivilizationRecoverItem(r) })
	if err != nil {
		t.Fatal(err)
	}
	check(c, 30)
	for _, kind := range []string{"no entry", "locked", "stale", "missing energy"} {
		r := maker()
		if kind != "no entry" {
			if _, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816); er != nil {
				t.Fatal(er)
			}
		}
		switch kind {
		case "locked":
			r.Set(Key(2004, 5150), 0)
		case "stale":
			p, _ := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
			p.Period -= 7 * 86400
			writePrivate(r, joyCivilKey(816), p)
		case "missing energy":
			delete(r.Data, joyCivilEnergyKey(816))
		}
		if er := e.JoyLifeCivilizationRecoverItem(r); !IsRefusal(er) {
			t.Fatal(kind, er)
		}
	}
}
