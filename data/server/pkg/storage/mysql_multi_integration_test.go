package storage

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

// Only unique test accounts are touched; no shared game registry is modified.
func TestMySQLMultiRoleAcceptance(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stamp := time.Now().UnixNano()
	inits := map[string]func() *Role{}
	for i := 0; i < 81; i++ {
		id := stamp + int64(i)
		account := fmt.Sprintf("multi-test-%d-%d", stamp, i)
		inits[account] = func() *Role {
			return &Role{ID: id, Account: account, Attributes: map[string]any{}, State: map[string]int64{"count": 0}}
		}
	}
	mutate := func(rs map[string]*Role) error {
		for _, r := range rs {
			r.State["count"]++
		}
		return nil
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var durations []time.Duration
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			_, e := s.TransactionMany(inits, mutate)
			if e != nil {
				t.Error(e)
				return
			}
			mu.Lock()
			durations = append(durations, time.Since(start))
			mu.Unlock()
		}()
	}
	wg.Wait()
	refusal := errors.New("test refusal")
	_, err = s.TransactionMany(inits, func(rs map[string]*Role) error { mutate(rs); return refusal })
	if !errors.Is(err, refusal) {
		t.Fatalf("refusal: %v", err)
	}
	other, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for account, init := range inits {
		r, e := other.LoadOrCreate(account, init)
		if e != nil {
			t.Fatal(e)
		}
		if r.State["count"] != 8 {
			t.Fatalf("lost update or rollback: %d", r.State["count"])
		}
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	if len(durations) != 8 {
		t.Fatal("incomplete transactions")
	}
	t.Logf("81 participants, 8 concurrent commits, rollback and reopened persistence: p50=%s max=%s", durations[3], durations[7])
}
