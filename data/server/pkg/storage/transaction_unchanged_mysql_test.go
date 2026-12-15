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

func TestTransactionIfChangedMySQL(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL integration not configured")
	}
	s, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	account := fmt.Sprintf("b-no-op-%d", time.Now().UnixNano())
	private := json.RawMessage(`{"longfield":9223372036854775807,"a":1,"nest":{"longfield":2,"a":3}}`)
	init := func() *Role {
		return &Role{Account: account, ID: 99990, Attributes: map[string]any{}, State: map[string]int64{"remainder": 987}, Data: map[string]json.RawMessage{"no-op:private": private}}
	}
	if _, err = s.TransactionIfChanged(account, init, func(*Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	version := func() int64 {
		t.Helper()
		var v int64
		if err := s.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := version()
	// An old timestamp makes an accidental UPDATE visible even when all polls
	// finish within one TIMESTAMP-resolution second.
	if _, err = s.db.Exec("UPDATE roles SET updated_at='2000-01-01 00:00:00' WHERE account_key=?", accountKey(account)); err != nil {
		t.Fatal(err)
	}
	updated := func() string {
		t.Helper()
		var value string
		if err := s.db.QueryRow("SELECT CAST(updated_at AS CHAR) FROM roles WHERE account_key=?", accountKey(account)).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	updatedBefore := updated()
	if _, err = s.LoadOrCreate(account, init); err != nil {
		t.Fatal(err)
	}
	cacheKey := s.cacheKey(account)
	before, err := s.cache.Get(context.Background(), cacheKey).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.cache.Expire(context.Background(), cacheKey, 2*time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err = s.TransactionIfChanged(account, init, func(r *Role) error { r.Data["no-op:private"] = append(json.RawMessage(nil), private...); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.cache.Get(context.Background(), cacheKey).Bytes()
	if err != nil || string(before) != string(after) || version() != v || updated() != updatedBefore {
		t.Fatal("no-op changed version/cache", err)
	}
	if ttl, er := s.cache.TTL(context.Background(), cacheKey).Result(); er != nil || ttl > 2*time.Minute {
		t.Fatal("no-op refreshed cache TTL", ttl, er)
	}
	fail := errors.New("rollback")
	if _, err = s.TransactionIfChanged(account, init, func(r *Role) error { r.State["remainder"] = 0; return fail }); !errors.Is(err, fail) || version() != v {
		t.Fatal("failure wrote", err)
	}
	if _, err = s.TransactionIfChanged(account, init, func(r *Role) error { r.State["remainder"] = 654; return nil }); err != nil {
		t.Fatal(err)
	}
	if version() != v+1 {
		t.Fatal("real change not committed")
	}
	if _, err = s.TransactionIfChanged(account, init, func(r *Role) error {
		r.Data["no-op:private"] = json.RawMessage(`{"longfield":9223372036854775806,"a":1,"nest":{"longfield":2,"a":3}}`)
		return nil
	}); err != nil || version() != v+2 {
		t.Fatal("exact large integer change lost", err)
	}
	reopened, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(account, init)
	if err != nil || r.State["remainder"] != 654 {
		t.Fatal("reopen", r, err)
	}
	var privateResult struct {
		LongField int64 `json:"longfield"`
	}
	if err = json.Unmarshal(r.Data["no-op:private"], &privateResult); err != nil || privateResult.LongField != 9223372036854775806 {
		t.Fatal("large private integer not persisted", privateResult, err)
	}
	t.Log("MySQL: 10 RawMessage rewrites retain version/updated_at/cache and TTL; rollback unchanged; state and exact large-integer changes each increment version and survive reopen")
}
