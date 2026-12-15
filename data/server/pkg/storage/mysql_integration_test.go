package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// Explicit opt-in; only a unique deployment-test account is modified.
func TestMySQLRedisPersistence(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	account := fmt.Sprintf("storage-test-%d", time.Now().UnixNano())
	initial := func() *Role {
		return &Role{ID: time.Now().UnixMilli(), Account: account, Attributes: map[string]any{"counter": float64(0)}}
	}
	if _, err = s.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := s.Transaction(account, initial, func(r *Role) error { r.Attributes["counter"] = r.Attributes["counter"].(float64) + 1; return nil })
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	refused := errors.New("intentional refusal")
	_, err = s.Transaction(account, initial, func(r *Role) error { r.Attributes["counter"] = float64(999); return refused })
	if !errors.Is(err, refused) {
		t.Fatal("rollback did not return refusal")
	}
	check := func(store *Store) {
		t.Helper()
		r, e := store.LoadOrCreate(account, initial)
		if e != nil {
			t.Fatal(e)
		}
		if r.Attributes["counter"] != float64(8) {
			t.Fatalf("lost or uncommitted update: %v", r.Attributes["counter"])
		}
	}
	check(s)
	var version int64
	if err = s.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&version); err != nil {
		t.Fatal(err)
	}
	key := s.cacheKey(account)
	if n, e := s.cache.Exists(context.Background(), key).Result(); e != nil || n != 1 {
		t.Fatalf("cache population failed: %v", e)
	}
	if err = s.cache.Del(context.Background(), key).Err(); err != nil {
		t.Fatal(err)
	}
	check(s) // cache miss reloads authoritative MySQL row.
	s.cache.Close()
	check(s) // cache unavailable remains usable.
	other, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	check(other) // newly opened storage instance sees committed state.
	t.Log("concurrent updates, refusal rollback, Redis population/miss/outage and reopened persistence passed")
}
