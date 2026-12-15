package storage

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func checkFreshRankProjection(t *testing.T, s *Store) {
	t.Helper()
	account := fmt.Sprintf("rank-projection-%d", time.Now().UnixNano())
	initial := func() *Role {
		return &Role{ID: time.Now().UnixNano() / 1000, Account: account, Attributes: map[string]any{"1061": float64(1), "score": float64(3), "unrelated": "excluded"}, State: map[string]int64{"day": 7}}
	}
	role, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Transaction(account, initial, func(r *Role) error { r.Attributes["score"] = float64(9); return nil }); err != nil {
		t.Fatal(err)
	}
	rows, err := s.FreshRankingProjection(RankingProjection{Attributes: []string{"score", "missing"}, State: []string{"day", "absent"}, Data: []string{"missing"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == role.ID {
			if len(r.Attributes) != 1 || r.Attributes["score"] != float64(9) || len(r.State) != 1 || r.State["day"] != 7 || len(r.Data) != 0 {
				t.Fatalf("incorrect fresh projection: %+v", r)
			}
			return
		}
	}
	t.Fatal("role missing")
}
func TestFreshRankingProjection(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	checkFreshRankProjection(t, s)
}

func TestDisplayRankingProjectionIsolation(t *testing.T) {
	s := displayRankFixture(t, 2)
	p := RankingProjection{Attributes: []string{"nested"}, Data: []string{"activity"}}
	first, err := s.DisplayRankingProjection(p)
	if err != nil {
		t.Fatal(err)
	}
	first[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] = float64(99)
	first[0].Data["activity"][0] = 'x'
	second, err := s.DisplayRankingProjection(p)
	if err != nil {
		t.Fatal(err)
	}
	if second[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] != float64(1) || second[0].Data["activity"][0] != '{' || len(second[0].State) != 0 || len(second[0].Attributes) != 1 {
		t.Fatal("mutable projected cache leaked")
	}
}
func TestMySQLFreshRankingProjection(t *testing.T) {
	path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if path == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	checkFreshRankProjection(t, s)
}
func TestRankingSnapshotBeyondTenThousand(t *testing.T) {
	s := displayRankFixture(t, 10001)
	rows, err := s.RankingRoles()
	if err != nil || len(rows) != 10001 {
		t.Fatalf("roles=%d error=%v", len(rows), err)
	}
}
