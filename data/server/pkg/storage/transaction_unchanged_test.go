package storage

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func TestTransactionIfChangedDurability(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	init := func() *Role {
		return &Role{Account: "no-op", ID: 123, Attributes: map[string]any{}, State: map[string]int64{"remainder": 987}}
	}
	if _, err = s.TransactionIfChanged("no-op", init, func(*Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	file := s.file("no-op")
	stamp := time.Unix(1234567890, 0)
	if err = os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err = s.TransactionIfChanged("no-op", init, func(r *Role) error { r.State["remainder"] = 987; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(file)
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatal("unchanged transaction rewrote file", info, err)
	}
	fail := errors.New("callback failure")
	if _, err = s.TransactionIfChanged("no-op", init, func(r *Role) error { r.State["remainder"] = 0; return fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	failures := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TransactionIfChanged("no-op", init, func(r *Role) error {
				r.State["claims"]++
				r.Data = map[string]json.RawMessage{"actual": json.RawMessage(`{"saved":true}`)}
				return nil
			})
			failures <- err
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s, err = New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.TransactionIfChanged("no-op", init, func(*Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if r.State["claims"] != 32 || r.State["remainder"] != 987 || len(r.Data["actual"]) == 0 {
		t.Fatal("failed/concurrent/reopen state", r)
	}
	t.Log("10 identical transactions: zero file rewrites; 32 concurrent changes persisted; failure rolled back; restart preserved metadata")
}
