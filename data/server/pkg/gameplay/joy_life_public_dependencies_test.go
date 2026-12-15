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

func TestJoyLifePublicDependenciesDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			s, er = storage.OpenConfig(f)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	account := fmt.Sprintf("joy-dependency-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: time.Now().UnixMilli() * 100, Account: account, Attributes: map[string]any{"1061": int64(1)}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	makers := map[string]func() *storage.Role{account: maker}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[account]
		if _, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814); er != nil {
			return er
		}
		_, er := e.JoyLifeEnergyUse(r, 814, 1)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(900 * time.Second)
	abort := errors.New("rollback")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.JoyLifeRecoverItem(rs[account]); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	r, err := a.LoadOrCreate(account, maker)
	if err != nil || Get(r, Key(13005, 155011)) != 29 {
		t.Fatal("rollback recovery leaked", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.JoyLifeRecoverItem(rs[account]) })
			results <- er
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
	r, err = c.LoadOrCreate(account, maker)
	if err != nil || Get(r, Key(13005, 155011)) != 30 {
		t.Fatal("duplicate/absent recovery", err)
	}
	energy, err := readPrivate[*JoyLifeEnergy](r, "joy-life:energy:v1")
	if err != nil || energy.Luck != 1 {
		t.Fatal("recovery changed luck", energy, err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.JoyLifePracticeCommand(rs[account], "getChangeData", 814); er != nil {
			return er
		}
		if Get(rs[account], Key(13005, 155011)) != 30 {
			return errors.New("other recovery clock duplicated grant")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := e.ChatScope(r, "3-814")
	if err != nil {
		t.Fatal(err)
	}
	other := *r
	other.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		other.Attributes[k] = v
	}
	other.Set(1061, 2)
	otherScope, err := e.ChatScope(&other, "3-814")
	if err != nil || scope == otherScope {
		t.Fatal("cross-server chat leak", err)
	}
	other.Set(Key(2004, 5150), false)
	if _, er := e.ChatScope(&other, "3-814"); !IsRefusal(er) {
		t.Fatal("locked chat")
	}
	for _, wire := range []string{"3-814,1", "3-0814", "3-815"} {
		if _, er := e.ChatScope(r, wire); !IsRefusal(er) {
			t.Fatal("invalid channel", wire, er)
		}
	}
	world := &storage.Role{ID: 9, Account: "world", Attributes: map[string]any{}}
	group, err := e.JoyLifeActivityGroup(world, r)
	if err != nil || group.(map[string]any)["serverList"].([]int64)[0] != 1 {
		t.Fatal(group, err)
	}
}
