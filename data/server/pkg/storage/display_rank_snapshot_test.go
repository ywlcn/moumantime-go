package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func displayRankFixture(tb testing.TB, n int) *Store {
	tb.Helper()
	s, err := New(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { s.Close() })
	for i := 0; i < n; i++ {
		r := &Role{ID: int64(i + 1), Account: fmt.Sprintf("rank-%d", i), Attributes: map[string]any{"score": i, "nested": map[string]any{"rows": []any{float64(1)}}}, State: map[string]int64{"period": 1}, Data: map[string]json.RawMessage{"activity": json.RawMessage(`{"score":1}`)}}
		raw, err := json.Marshal(r)
		if err != nil {
			tb.Fatal(err)
		}
		if err = os.WriteFile(s.file(r.Account), raw, 0600); err != nil {
			tb.Fatal(err)
		}
	}
	return s
}
func expireDisplayRank(s *Store) {
	s.displayRankMu.Lock()
	if s.displayRank != nil {
		s.displayRank.expires = time.Now().Add(-time.Second)
	}
	s.displayRankMu.Unlock()
}

func TestDisplayRankingSnapshotIsolationFreshAndExpiry(t *testing.T) {
	s := displayRankFixture(t, 2)
	first, err := s.DisplayRankingRoles()
	if err != nil {
		t.Fatal(err)
	}
	account := first[0].Account
	first[0].ID = -1
	first[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] = float64(99)
	first[0].State["period"] = 9
	first[0].Data["activity"][0] = '!'
	first[1] = nil
	second, err := s.DisplayRankingRoles()
	if err != nil || len(second) != 2 || second[0].ID <= 0 || second[1] == nil || second[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] != float64(1) || second[0].State["period"] != 1 || second[0].Data["activity"][0] != '{' {
		t.Fatal("cached snapshot escaped", err)
	}
	_, err = s.Transaction(account, nil, func(r *Role) error { r.Attributes["score"] = 999; return nil })
	if err != nil {
		t.Fatal(err)
	}
	cached, _ := s.DisplayRankingRoles()
	fresh, err := s.RankingRoles()
	if err != nil {
		t.Fatal(err)
	}
	find := func(rows []*Role) float64 {
		for _, r := range rows {
			if r.Account == account {
				return r.Attributes["score"].(float64)
			}
		}
		return -1
	}
	if find(cached) == 999 || find(fresh) != 999 {
		t.Fatal("display/fresh semantics lost")
	}
	expireDisplayRank(s)
	renewed, err := s.DisplayRankingRoles()
	if err != nil || find(renewed) != 999 {
		t.Fatal("expiry did not refresh", err)
	}
	other := displayRankFixture(t, 0)
	rows, err := other.DisplayRankingRoles()
	if err != nil || len(rows) != 0 {
		t.Fatal("cross-store contamination", err)
	}
	s.Close()
	reopened, err := New(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	rows, err = reopened.DisplayRankingRoles()
	if err != nil || find(rows) != 999 {
		t.Fatal("reopen lost committed data", err)
	}
}

func TestDisplayRankingSnapshotConcurrentSingleRefresh(t *testing.T) {
	s := displayRankFixture(t, 100)
	var scans atomic.Int64
	load := func() ([]*Role, error) { scans.Add(1); return s.RankingRoles() }
	for round := 0; round < 2; round++ {
		expireDisplayRank(s)
		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make(chan error, 32)
		for i := 0; i < 32; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				rows, err := s.displayRankingRoles(load)
				if err != nil {
					errs <- err
					return
				}
				if len(rows) != 100 {
					errs <- fmt.Errorf("rows %d", len(rows))
				}
				rows[0].Attributes["score"] = -1
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
		if scans.Load() != int64(round+1) {
			t.Fatalf("concurrent fill scans=%d", scans.Load())
		}
	}
}

func TestDisplayRankingSnapshotFailureDoesNotExtendTTL(t *testing.T) {
	s := displayRankFixture(t, 1)
	if _, err := s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	expireDisplayRank(s)
	if err := os.WriteFile(s.file("rank-0"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.DisplayRankingRoles(); err == nil || rows != nil {
		t.Fatal("expired cache hid load failure")
	}
	if s.displayRankFlight != nil || s.displayRank.expires.After(time.Now()) {
		t.Fatal("failure retained inflight or extended cache")
	}
}

func BenchmarkDisplayRankingSnapshot(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := displayRankFixture(b, n)
			for _, mode := range []string{"fresh", "display-hot", "display-cold"} {
				b.Run(mode, func(b *testing.B) {
					if _, err := s.DisplayRankingRoles(); err != nil {
						b.Fatal(err)
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						var err error
						if mode == "fresh" {
							_, err = s.RankingRoles()
						} else {
							if mode == "display-cold" {
								expireDisplayRank(s)
							}
							_, err = s.DisplayRankingRoles()
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}
