package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestActivityRechargeCountFreshAndScope(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := int64(1); i <= 7; i++ {
		account := fmt.Sprint("recharge-", i)
		server, period, union, recharge, joined := int64(1), int64(100), int64(8), int64(10), true
		switch i {
		case 3:
			server = 2
		case 4:
			period = 99
		case 5:
			union = 9
		case 6:
			recharge = 0
		case 7:
			joined = false
		}
		data, _ := json.Marshal(map[string]any{"Period": period, "Union": union, "Recharge": recharge, "Joined": joined})
		_, err = s.LoadOrCreate(account, func() *Role {
			return &Role{ID: i, Account: account, Attributes: map[string]any{"1061": server}, Data: map[string]json.RawMessage{"activity:802": data}}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	count, err := s.ActivityRechargeCount(1, 100, 8, 1)
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	_, err = s.Transaction("recharge-2", func() *Role { return nil }, func(r *Role) error {
		r.Data["activity:802"] = json.RawMessage(`{"Period":100,"Union":8,"Recharge":0,"Joined":true}`)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	count, err = s.ActivityRechargeCount(1, 100, 8, 1)
	if err != nil || count != 0 {
		t.Fatalf("stale recharge count=%d err=%v", count, err)
	}
}

// Opt-in candidate schema only. This test never migrates a schema itself.
func TestMySQLActivityRechargeIndexedCount(t *testing.T) {
	path := os.Getenv("SHIGUANG_RANK_INDEX_TEST_CONFIG")
	if path == "" {
		t.Skip("candidate ranking index integration not enabled")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ready, err := s.hasRankingIndexes()
	if err != nil || !ready {
		t.Fatalf("explicit ranking migration required: %v", err)
	}
	nonce := time.Now().UnixNano()
	server := nonce%1000000000 + 1000
	period := int64(100)
	union := int64(8)
	for i := int64(1); i <= 2; i++ {
		a := fmt.Sprintf("recharge-index-%d-%d", nonce, i)
		_, err = s.LoadOrCreate(a, func() *Role {
			return &Role{ID: nonce/1000 + i, Account: a, Attributes: map[string]any{"1061": server}, Data: map[string]json.RawMessage{"activity:802": json.RawMessage(`{"Period":100,"Union":8,"Recharge":10,"Joined":true}`)}}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	count, err := s.ActivityRechargeCount(server, period, union, nonce/1000+1)
	if err != nil || count != 1 {
		t.Fatalf("indexed count=%d error=%v", count, err)
	}
	rows, err := s.db.Query("EXPLAIN SELECT COUNT(*) FROM roles WHERE rank_server=? AND rank_a802_period=? AND rank_a802_union=? AND rank_a802_joined=1 AND rank_a802_recharge>0", server, period, union)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	if !rows.Next() {
		t.Fatal("missing explain")
	}
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	if err = rows.Scan(dest...); err != nil {
		t.Fatal(err)
	}
	for i, column := range columns {
		if column == "key" {
			key, _ := values[i].([]byte)
			if string(key) != "idx_rank_a802_recharge" {
				t.Fatalf("query did not select ranking index: %v", values)
			}
		}
	}
}
