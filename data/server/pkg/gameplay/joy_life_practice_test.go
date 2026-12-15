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

func TestJoyLifePracticeElapsedConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("joy-life-practice-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return &storage.Role{ID: 12345, Account: account, Attributes: map[string]any{}} }
	command := func(s *storage.Store, op string, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var x error
			out, x = e.JoyLifePracticeCommand(r, op, 814)
			if x == nil && abort {
				return errors.New("forced rollback")
			}
			return x
		})
		return out, er
	}
	if _, er := command(a, "getUserDataForEnterActivity", false); !IsRefusal(er) {
		t.Fatal("locked initialization accepted", er)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error { r.Set(Key(2004, 5150), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	out, err := command(a, "getUserDataForEnterActivity", false)
	if err != nil {
		t.Fatal(err)
	}
	u := out.(map[string]any)["userData"].(map[string]any)
	if u["stateId"] != int64(1001) || u["practiceVal"] != int64(0) || u["practiceSpeed"] != int64(100) {
		t.Fatal("not original first state", u)
	}
	if _, er := command(a, "leaveSecondMenu", false); !IsRefusal(er) {
		t.Fatal("unopened menu left", er)
	}
	if _, err = command(a, "enterSecondMenu", false); err != nil {
		t.Fatal(err)
	}
	if _, err = command(a, "startMeditate", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Second)
	if _, err = command(a, "startMeditate", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Second)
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
			_, er := command(s, "getChangeData", false)
			errs <- er
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	read := func(s *storage.Store) *JoyLifePractice {
		r, er := s.LoadOrCreate(account, maker)
		if er != nil {
			t.Fatal(er)
		}
		p, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if er != nil {
			t.Fatal(er)
		}
		return p
	}
	if p := read(b); p.Practice != 100 {
		t.Fatal("concurrent query duplicated or start lost partial minute", p)
	}
	now = now.Add(90 * time.Second)
	if _, er := command(a, "getChangeData", true); er == nil {
		t.Fatal("rollback missing")
	}
	if p := read(b); p.Practice != 100 {
		t.Fatal("rollback leaked practice", p)
	}
	if _, err = command(b, "getChangeData", false); err != nil {
		t.Fatal(err)
	}
	if p := read(a); p.Practice != 200 {
		t.Fatal("offline cycles mismatch", p)
	}
	c := open()
	defer c.Close()
	if p := read(c); p.Practice != 200 || !p.InMenu {
		t.Fatal("reopen mismatch", p)
	}
	now = now.Add(30 * time.Second)
	if _, err = command(c, "leaveSecondMenu", false); err != nil {
		t.Fatal(err)
	}
	if p := read(a); p.Practice != 300 || p.InMenu {
		t.Fatal("fractional cycle/menu leave not persisted", p)
	}
	now = now.Add(-time.Minute)
	if _, err = command(a, "getChangeData", false); err != nil {
		t.Fatal(err)
	}
	if p := read(a); p.Practice != 300 {
		t.Fatal("clock rollback changed credited practice", p)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = command(a, "getUserDataForEnterActivity", false); err != nil {
		t.Fatal(err)
	}
	if p := read(a); p.Practice != 0 || p.Meditating {
		t.Fatal("new week reused old practice", p)
	}
}
