package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestNodeAppointTriggerConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	locked := &storage.Role{Attributes: map[string]any{}}
	locked.Set(5001, 29)
	if !IsRefusal(e.Trigger(locked, 8)) || Get(locked, Key(14010, 8)) != 0 {
		t.Fatal("locked node triggered")
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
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
	// File mode has process-local locking; cross-store concurrency is exercised
	// against the shared MySQL/Redis backend only.
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("node-appoint-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := &storage.Role{Account: account, Attributes: map[string]any{}}
		r.Set(5001, 30)
		return r
	}
	if _, err := a.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		go func(s *storage.Store) {
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.Trigger(r, 8) })
			results <- err
		}(s)
	}
	for i := 0; i < 12; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(14010, 8)) != 1 || Get(r, Key(6010, 1006)) != 1 || Get(r, Key(21010, 1006)) != 27 {
		t.Fatal("node trigger not durable")
	}
	if Get(r, Key(23010, 1006)) != 0 || Get(r, Key(13005, 110124)) != 0 {
		t.Fatal("trigger granted reward")
	}
	if !IsRefusal(e.StartMapAppoint(r, 1006, []int64{999999})) {
		t.Fatal("unowned appointment accepted")
	}
	giant := cfg.Tables["Giant"][0].N("tid")
	r.Set(Key(1022, giant), 1)
	if err := e.StartMapAppoint(r, 1006, []int64{giant}); err != nil {
		t.Fatal(err)
	}
	deadline := Get(r, Key(17010, 1006))
	if err := e.Trigger(r, 8); err != nil || Get(r, Key(6010, 1006)) != 2 || Get(r, Key(17010, 1006)) != deadline {
		t.Fatal("replay reset active appointment")
	}
	if _, err := e.CommitMapAppoint(r, 1006); !IsRefusal(err) {
		t.Fatal("early reward accepted")
	}
}
