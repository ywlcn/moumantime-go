package storage

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestMySQLMultiKeepsUnchangedVersionAndCombatCache(t *testing.T) {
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
	a := fmt.Sprintf("multi-live-%d-a", stamp)
	b := fmt.Sprintf("multi-live-%d-b", stamp)
	defer func() {
		_, _ = s.db.Exec("DELETE FROM roles WHERE account_key IN (?,?)", accountKey(a), accountKey(b))
	}()
	inits := map[string]func() *Role{
		a: func() *Role {
			return &Role{ID: stamp, Account: a, Attributes: map[string]any{}, State: map[string]int64{}}
		},
		b: func() *Role {
			return &Role{ID: stamp + 1, Account: b, Attributes: map[string]any{}, State: map[string]int64{}}
		},
	}
	if _, err = s.TransactionMany(inits, func(rs map[string]*Role) error {
		if rs[a].State == nil {
			rs[a].State = map[string]int64{}
		}
		rs[a].State["n"] = 1
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err = s.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(b)).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if _, err = s.TransactionMany(inits, func(rs map[string]*Role) error {
		rs[b].DerivedStamp = 99
		rs[b].SyncValid = true
		rs[b].UnlockSyncedSec = 5
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var after int64
	if err = s.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(b)).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != version {
		t.Fatalf("unchanged participant rewritten: %d -> %d", version, after)
	}
	if _, err = s.TransactionMany(inits, func(rs map[string]*Role) error {
		if rs[b].DerivedStamp != 99 || !rs[b].SyncValid || rs[b].UnlockSyncedSec != 5 {
			t.Fatalf("combat cache lost: %+v", rs[b])
		}
		if rs[a].State["n"] != 1 {
			t.Fatal("changed participant lost")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
