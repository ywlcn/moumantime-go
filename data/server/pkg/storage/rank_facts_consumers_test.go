package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func testRankFactConsumers(t *testing.T, s *Store) {
	t.Helper()
	base := time.Now().UnixNano() / 1000000
	prefix := fmt.Sprintf("fact-consumer-%d-", time.Now().UnixNano())
	now, lo, hi := int64(1000), int64(100), int64(200)
	for i := int64(0); i < 8; i++ {
		account := fmt.Sprint(prefix, i)
		r := &Role{ID: base + i, Account: account, Attributes: map[string]any{"1061": base, "202007": true, "206007": int64(100)}, Data: map[string]json.RawMessage{}}
		period, score, joined := lo, int64(20), true
		switch i {
		case 0:
			r.Set(302007, true)
			r.Set(306007, 110)
		case 1:
			r.Set(206007, 90)
			score = 40
		case 2:
			r.Set(206007, now+1)
			score = 40
		case 3:
			r.Set(1061, base+1)
			score = 999
		case 4:
			r.Set(202007, false)
			period = hi
			score = 10
		case 5:
			r.Set(206007, 0)
			period = lo - 1
			score = 999
		case 6:
			r.Set(206007, 70)
			joined = false
			score = 999
		case 7:
			r.Set(206007, 60)
			score = 0
		}
		r.Data["activity:802"], _ = json.Marshal(map[string]any{"Period": period, "Score": score, "Joined": joined})
		if _, err := s.LoadOrCreate(account, func() *Role { return r }); err != nil {
			t.Fatal(err)
		}
	}
	ages, err := s.AgeRankParticipants(base, []int64{2, 3, 2}, now)
	if err != nil {
		t.Fatal(err)
	}
	pairs := map[string]bool{}
	for _, r := range ages {
		for _, id := range []int64{2, 3} {
			if roleNumber(r, fmt.Sprint(id*100000+6007)) > 0 {
				pairs[fmt.Sprintf("%d:%d", r.ID, id)] = true
			}
		}
	}
	if len(pairs) != 5 || !pairs[fmt.Sprintf("%d:3", base)] {
		t.Fatalf("age pairs=%v", pairs)
	}
	check := func(expectedID int64) {
		t.Helper()
		rows, err := s.RankSummaryParticipants(base, []int64{802}, lo, hi)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("summary count=%d", len(rows))
		}
		if rows[0].ID != expectedID || rows[1].ID != base+4 {
			t.Fatalf("summary ids %d/%d", rows[0].ID, rows[1].ID)
		}
	}
	check(base + 1)
	_, err = s.Transaction(prefix+"1", func() *Role { return &Role{ID: base + 1, Account: prefix + "1", Attributes: map[string]any{}} }, func(r *Role) error {
		r.Data["activity:802"] = json.RawMessage(`{"Period":100,"Score":0,"Joined":true}`)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	check(base + 2)
	_, err = s.Transaction(prefix+"2", func() *Role { return &Role{ID: base + 2, Account: prefix + "2", Attributes: map[string]any{}} }, func(r *Role) error { delete(r.Data, "activity:802"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	check(base)
}

func TestRankFactConsumersFreshScopes(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testRankFactConsumers(t, s)
}
func TestMySQLRankFactConsumers(t *testing.T) {
	path := os.Getenv("SHIGUANG_RANK_INDEX_TEST_CONFIG")
	if path == "" {
		t.Skip("explicit migrated isolated SQL configuration required")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testRankFactConsumers(t, s)
}
