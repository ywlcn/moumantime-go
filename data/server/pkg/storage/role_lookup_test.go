package storage

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

func TestRoleLookupBoundedPublicProfiles(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	verifyRoleLookup(t, s)
}

func TestRoleLookupMySQLProfilesAndLatency(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := verifyRoleLookup(t, s)
	times := make([]time.Duration, 100)
	for i := range times {
		start := time.Now()
		got, er := s.RolesByID([]int64{id})
		times[i] = time.Since(start)
		if er != nil || got[id] == nil {
			t.Fatal("lookup", er)
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Logf("100 single-profile reads: p50=%s p95=%s max=%s", times[49], times[94], times[99])
}

func verifyRoleLookup(t *testing.T, s *Store) int64 {
	t.Helper()
	seed := time.Now().UnixNano()
	base := seed%1000000000000 + 4000000000000
	for i := int64(0); i < 3; i++ {
		account := fmt.Sprintf("role-lookup-%d-%d", seed, i)
		if i == 2 {
			account = "\x00" + account
		}
		id := base + i
		_, err := s.LoadOrCreate(account, func() *Role { return &Role{ID: id, Account: account, Attributes: map[string]any{}} })
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.RolesByID([]int64{base, base, base + 2, base + 3, -1})
	if err != nil || len(got) != 1 || got[base] == nil {
		t.Fatal("bounded public lookup", err, len(got))
	}
	if _, err = s.RolesByID(make([]int64, 101)); err == nil {
		t.Fatal("unbounded lookup")
	}
	return base
}
