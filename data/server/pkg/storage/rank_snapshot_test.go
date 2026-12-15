package storage

import "testing"

func TestRankingSnapshotExcludesSystemLedgers(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PlayerInviteCode("one"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Transaction("one", func() *Role { return &Role{ID: 123, Account: "one", Attributes: map[string]any{"24001": int64(100)}} }, func(*Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	rows, err := s.RankingRoles()
	if err != nil || len(rows) != 1 || rows[0].ID != 123 {
		t.Fatalf("ranking includes system records: %#v %v", rows, err)
	}
}
