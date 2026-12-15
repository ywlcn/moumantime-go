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

func TestJoyLifeSkyEnergyDurable(t *testing.T) {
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
	account := fmt.Sprintf("joy-sky-energy-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	use := func(s *storage.Store, n int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, er := e.JoyLifeCivilizationEnergyUse(r, 817, n)
			if er == nil && abort {
				return errors.New("forced rollback")
			}
			return er
		})
		return er
	}
	if er := use(a, 1, true); er == nil || IsRefusal(er) {
		t.Fatal("rollback", er)
	}
	if er := use(a, 31, false); !IsRefusal(er) {
		t.Fatal("overdraw", er)
	}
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
			results <- use(s, 3, false)
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for er := range results {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 10 {
		t.Fatal("energy overdraw", wins)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if err != nil || p.Practice != 3000 || Get(r, Key(13005, 177109)) != 0 || Get(r, Key(13005, 155011)) != 0 {
		t.Fatal("durable/814 isolation", p, err)
	}
	if n, er := e.JoyLifeEnergyUsed(r); er != nil || n != 30 {
		t.Fatal("counter", n, er)
	}
	if Get(r, Key(13005, 173112)) != 0 {
		t.Fatal("263 energy leak")
	}
	now = now.Add(899 * time.Second)
	if er := use(a, 1, false); !IsRefusal(er) {
		t.Fatal("early recovery", er)
	}
	now = now.Add(time.Second)
	if er := use(a, 1, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	v, err := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(817))
	if err != nil || v.Used != 31 || v.Luck != 31 || Get(r, Key(13005, 177109)) != 0 {
		t.Fatal("recovery not exactly1", v, err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := use(a, 1, false); !IsRefusal(er) {
		t.Fatal("crossactivity", er)
	}
}
