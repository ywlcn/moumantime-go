package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestRankingFactsDeltaIgnoresUnrelatedResources(t *testing.T) {
	r := &Role{ID: 7, Account: "fact-unit", Attributes: map[string]any{"1061": int64(1), "102007": true, "106007": int64(99), "5001": int64(8)}, Data: map[string]json.RawMessage{"activity:802": json.RawMessage(`{"Period":100,"Joined":true,"Score":3,"Union":8}`)}}
	cfg := &RankingFactConfig{Ranks: []RankFactDefinition{{ID: 101, Attribute: 5001}}}
	before, err := extractRankingFacts(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 3 || !before["age:1"].Eligible || before["age:1"].Score != 99 {
		t.Fatal("missing bool age/numeric rank fact", before)
	}
	r.Attributes["101000"] = int64(50)
	after, err := extractRankingFacts(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	removed, changed := rankingFactsDelta(before, after)
	if len(removed) != 0 || len(changed) != 0 {
		t.Fatal("unrelated resource rewrote facts")
	}
	// Native JSON reads may return the same fields with another key order.
	r.Data["activity:802"] = json.RawMessage(`{ "Union":8, "Score":3, "Joined":true, "Period":100 }`)
	after, err = extractRankingFacts(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	removed, changed = rankingFactsDelta(before, after)
	if len(removed) != 0 || len(changed) != 0 {
		t.Fatal("JSON representation rewrote unchanged facts")
	}
	// A no-op must not issue even one statement; nil tx makes this observable.
	if err = applyRankingFacts(context.Background(), nil, "key", before, after); err != nil {
		t.Fatal(err)
	}
	r.Data["activity:802"] = json.RawMessage(`{"Period":100,"Joined":true,"Score":9,"Union":8}`)
	after, err = extractRankingFacts(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	removed, changed = rankingFactsDelta(before, after)
	if len(removed) != 0 || len(changed) != 1 || changed[0].Kind != "activity:802" || changed[0].Score != 9 {
		t.Fatal("changed wrong kinds", removed, changed)
	}
	r.Attributes["102007"] = false
	after, err = extractRankingFacts(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	removed, _ = rankingFactsDelta(before, after)
	if len(removed) != 1 || removed[0] != "age:1" {
		t.Fatal("reset left age fact", removed)
	}
}

func TestMySQLRankingFactsAtomicWritesAndImport(t *testing.T) {
	path := os.Getenv("SHIGUANG_RANK_INDEX_TEST_CONFIG")
	if path == "" {
		t.Skip("explicitly migrated candidate facts schema required")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.requireRankingFacts(); err != nil {
		t.Fatal(err)
	}
	nonce := time.Now().UnixNano()
	prefix := fmt.Sprintf("facts-atomic-%d-", nonce)
	initial := func(account string, id int64) func() *Role {
		return func() *Role {
			return &Role{ID: id, Account: account, Attributes: map[string]any{"1061": int64(7)}, Data: map[string]json.RawMessage{"activity:802": json.RawMessage(`{"Period":100,"Joined":true,"Score":4}`)}}
		}
	}
	a, b := prefix+"a", prefix+"b"
	initA, initB := initial(a, nonce/1000), initial(b, nonce/1000+1)
	for account, init := range map[string]func() *Role{a: initA, b: initB} {
		if _, err = s.LoadOrCreate(account, init); err != nil {
			t.Fatal(err)
		}
	}
	check := func(account string, want int64) {
		t.Helper()
		var score int64
		if err := s.db.QueryRow("SELECT score FROM role_rank_facts WHERE account_key=? AND kind='activity:802'", accountKey(account)).Scan(&score); err != nil || score != want {
			t.Fatalf("fact score=%d want=%d err=%v", score, want, err)
		}
		roles, err := s.RolesByAccount([]string{account})
		if err != nil {
			t.Fatal(err)
		}
		var data struct{ Score int64 }
		if err = json.Unmarshal(roles[account].Data["activity:802"], &data); err != nil || data.Score != want {
			t.Fatalf("source score=%d want=%d err=%v", data.Score, want, err)
		}
	}
	check(a, 4)
	refused := errors.New("intentional failed reward")
	_, err = s.Transaction(a, initA, func(r *Role) error {
		r.Data["activity:802"] = json.RawMessage(`{"Period":100,"Joined":true,"Score":99}`)
		return refused
	})
	if !errors.Is(err, refused) {
		t.Fatal(err)
	}
	check(a, 4)
	_, err = s.TransactionMany(map[string]func() *Role{a: initA, b: initB}, func(rs map[string]*Role) error {
		rs[a].Data["activity:802"] = json.RawMessage(`{"Period":100,"Joined":true,"Score":7}`)
		rs[b].Data["activity:802"] = json.RawMessage(`{"Period":100,"Joined":true,"Score":9}`)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	check(a, 7)
	check(b, 9)
	_, err = s.TransactionMany(map[string]func() *Role{a: initA, b: initB}, func(rs map[string]*Role) error {
		rs[a].Data["activity:802"] = json.RawMessage(`{"Period":100,"Joined":true,"Score":100}`)
		rs[b].Account = "changed-invalid-owner"
		return nil
	})
	if err == nil {
		t.Fatal("partial multi accepted")
	}
	check(a, 7)
	check(b, 9)
	_, err = s.Transaction(a, initA, func(r *Role) error { delete(r.Data, "activity:802"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM role_rank_facts WHERE account_key=? AND kind='activity:802'", accountKey(a)).Scan(&count); err != nil || count != 0 {
		t.Fatal("deleted source left facts", count, err)
	}
	dir := t.TempDir()
	c := prefix + "import"
	raw, _ := json.Marshal(initial(c, nonce/1000+2)())
	if err = os.WriteFile(dir+"/role.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	count, err = s.ImportJSON(dir)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	check(c, 4)
	count, err = s.ImportJSON(dir)
	if err != nil || count != 0 {
		t.Fatal("import replaced existing role", count, err)
	}
	if _, err = s.db.Exec("DELETE FROM roles WHERE account_key=?", accountKey(c)); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow("SELECT COUNT(*) FROM role_rank_facts WHERE account_key=?", accountKey(c)).Scan(&count); err != nil || count != 0 {
		t.Fatal("role deletion left ranking facts", count, err)
	}
}
