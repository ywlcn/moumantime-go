package storage

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func testAuthorityQueries(t *testing.T, s *Store) {
	t.Helper()
	prefix := fmt.Sprintf("authority-%d-", time.Now().UnixNano())
	base := time.Now().UnixNano() / 1000000
	day := base // Unique target day also isolates optional SQL fixtures.
	for i := int64(1); i <= 7; i++ {
		account := fmt.Sprint(prefix, i)
		r := &Role{ID: base + i, Account: account, Attributes: map[string]any{"1061": base, "7001": "同名" + prefix, "2077": day, "3077": int64(100)}, State: map[string]int64{}}
		switch i {
		case 1:
			r.Attributes["3077"] = int64(200)
		case 3:
			r.Attributes["2077"] = day + 1
			r.State["monster:previous-day"] = day
			r.State["monster:previous-damage"] = 300
		case 4:
			r.Attributes["3077"] = int64(50)
			r.State["monster:previous-day"] = day
			r.State["monster:previous-damage"] = 999 // current wins
		case 5:
			r.Attributes["2077"] = day - 1
		case 6:
			r.Attributes["3077"] = int64(0)
		case 7:
			r.Attributes["1061"] = base + 1
			r.Attributes["7001"] = "unique" + prefix
		}
		if _, err := s.LoadOrCreate(account, func() *Role { return r }); err != nil {
			t.Fatal(err)
		}
	}
	count, err := s.MonsterRankAhead(day, 100, base+2)
	if err != nil || count != 2 {
		t.Fatalf("ahead=%d err=%v", count, err)
	}
	leader, err := s.MonsterRankLeader(day)
	if err != nil || leader == nil || leader.ID != base+3 {
		t.Fatalf("leader=%v err=%v", leader, err)
	}
	conflicts, err := s.RoleNameConflict(base, "同名"+prefix, base+2)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("conflicts=%v err=%v", conflicts, err)
	}
	for _, name := range []string{"unique" + prefix, "同名" + prefix + " ", "missing" + prefix} {
		rows, err := s.RoleNameConflict(base, name, base+2)
		if err != nil || len(rows) != 0 {
			t.Fatalf("name %q rows=%v err=%v", name, rows, err)
		}
	}
	_, err = s.Transaction(prefix+"1", func() *Role { return &Role{ID: base + 1, Account: prefix + "1", Attributes: map[string]any{}} }, func(r *Role) error { r.Set(3077, 50); return nil })
	if err != nil {
		t.Fatal(err)
	}
	count, err = s.MonsterRankAhead(day, 100, base+2)
	if err != nil || count != 1 {
		t.Fatalf("fresh ahead=%d err=%v", count, err)
	}
	_, err = s.Transaction(prefix+"3", func() *Role { return &Role{ID: base + 3, Account: prefix + "3", Attributes: map[string]any{}} }, func(r *Role) error { r.State["monster:previous-damage"] = 100; return nil })
	if err != nil {
		t.Fatal(err)
	}
	leader, err = s.MonsterRankLeader(day)
	if err != nil || leader == nil || leader.ID != base+2 {
		t.Fatalf("fresh tie leader=%v err=%v", leader, err)
	}
	if leader, err = s.MonsterRankLeader(day + 100); err != nil || leader != nil {
		t.Fatalf("empty leader=%v err=%v", leader, err)
	}
}

func TestAuthorityQueriesFresh(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testAuthorityQueries(t, s)
}

func TestMySQLAuthorityQueriesIndexed(t *testing.T) {
	path := os.Getenv("SHIGUANG_RANK_INDEX_TEST_CONFIG")
	if path == "" {
		t.Skip("explicit isolated migrated SQL configuration required")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testAuthorityQueries(t, s)
}
