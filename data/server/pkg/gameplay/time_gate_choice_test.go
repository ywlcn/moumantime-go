package gameplay

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"shiguang/pkg/storage"
)

func TestTimeGateChoiceRecoveryAndConcurrentCommit(t *testing.T) {
	e := ployTestEngine(t)
	locked := &storage.Role{Attributes: map[string]any{}}
	locked.Set(Key(11010, 4001), 1)
	e.RestoreChoiceEvents(locked)
	if Get(locked, Key(6010, 32)) != 0 {
		t.Fatal("stale guide bypassed actual prerequisite")
	}
	if _, err := e.MapChoose(locked, 32, 0); err == nil {
		t.Fatal("locked choice accepted")
	}
	locked.Set(Key(2004, 2024), 1)
	e.RestoreChoiceEvents(locked)
	if Get(locked, Key(6010, 32)) != 1 || Get(locked, Key(21010, 32)) != 24 || Get(locked, Key(13005, 101000)) != 0 || Get(locked, Key(2004, 2025)) != 0 {
		t.Fatal("recovery must only create the pending event at its configured position")
	}
	locked.Set(Key(6010, 32), 2)
	e.RestoreChoiceEvents(locked)
	if Get(locked, Key(6010, 32)) != 2 {
		t.Fatal("active event overwritten")
	}
	locked.Set(Key(6010, 32), 0)
	locked.Set(Key(23010, 32), 1)
	e.RestoreChoiceEvents(locked)
	if Get(locked, Key(6010, 32)) != 0 {
		t.Fatal("claimed event reopened")
	}

	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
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
	account := fmt.Sprintf("time-gate-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := &storage.Role{Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 2024), 1)
		r.Set(Key(11010, 4001), 1)
		return r
	}
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error { e.RestoreChoiceEvents(r); return nil }); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("abort choice transaction")
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.MapChoose(r, 32, 0); err != nil {
			return err
		}
		return injected
	}); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	start, results := make(chan struct{}), make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 != 0 {
			s = b
		}
		go func(s *storage.Store, index int) {
			<-start
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.MapChoose(r, 32, int64(index%2)); return err })
			results <- err
		}(s, i)
	}
	close(start)
	accepted := 0
	for i := 0; i < 12; i++ {
		if err := <-results; err == nil {
			accepted++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d choices", accepted)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	e.RestoreChoiceEvents(r)
	if Get(r, Key(6010, 32)) != 4 || Get(r, Key(23010, 32)) != 1 || Get(r, Key(13005, 101000)) != 10 {
		t.Fatal("rollback/replay/reopen lost exactly one reward")
	}
	if passed, err := e.Check(r, e.Config.Get("Mod", 2025)["unlock_con"], 0); err != nil || !passed {
		t.Fatal("completed choice did not satisfy original gate condition", err)
	}
}
